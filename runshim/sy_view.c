// sy_view.c — lets sy show an SDL program inside its own screen (run_view.go).
//
// sy builds this into a small library and starts the program with it
// (LD_PRELOAD) and SDL's offscreen driver, so the program has no window of
// its own. Each frame the program shows (SDL_GL_SwapWindow or
// SDL_RenderPresent) is copied into a shared file sy reads; the keys and the
// mouse sy sends come back as SDL events. Nothing in the program changes.
//
//   SY_VIEW_FRAME  the shared file: a 64-byte head, then two pictures
//   SY_VIEW_IN     a FIFO of lines from sy: keys, mouse, a new size, quit
//
// In a process that is not an SDL program (make, the compiler …) nothing here runs.

#define _GNU_SOURCE
#include <SDL3/SDL.h>
#include <dlfcn.h>
#include <fcntl.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <time.h>
#include <unistd.h>

#define SLOT_MAX (3840u * 2160u * 4u) // the biggest picture: 4K
#define HEAD 64

typedef struct {
	char magic[4];      // "SYV1"
	_Atomic uint32_t seq; // goes up by one for each picture finished
	uint32_t slot, w, h; // the picture finished last: its slot and size
	uint32_t pid;
} head_t;

static head_t *H;
static uint8_t *pix;
static int in_fd = -1;
static int ready = -1; // -1 not looked yet, 0 off, 1 on
static uint64_t last_ns;
static char inbuf[4096];
static size_t inlen;

#define REAL(name) static __typeof__(&name) real_##name; if (!real_##name) real_##name = (__typeof__(&name))dlsym(RTLD_NEXT, #name)
#define SDLF(name) ((__typeof__(&name))dlsym(RTLD_DEFAULT, #name))

static void setup(void) {
	if (ready >= 0)
		return;
	ready = 0;
	const char *fp = getenv("SY_VIEW_FRAME"), *ip = getenv("SY_VIEW_IN");
	if (!fp || !*fp)
		return;
	int fd = open(fp, O_RDWR);
	if (fd < 0)
		return;
	size_t size = HEAD + 2 * (size_t)SLOT_MAX;
	if (ftruncate(fd, size) != 0) {
		close(fd);
		return;
	}
	void *m = mmap(NULL, size, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
	close(fd);
	if (m == MAP_FAILED)
		return;
	H = m;
	pix = (uint8_t *)m + HEAD;
	memcpy(H->magic, "SYV1", 4);
	H->pid = (uint32_t)getpid();
	if (ip && *ip)
		in_fd = open(ip, O_RDONLY | O_NONBLOCK);
	ready = 1;
}

static uint64_t now_ns(void) {
	struct timespec t;
	clock_gettime(CLOCK_MONOTONIC, &t);
	return (uint64_t)t.tv_sec * 1000000000u + (uint64_t)t.tv_nsec;
}

// due: at most 40 pictures a second go to sy
static int due(void) {
	uint64_t n = now_ns();
	if (n - last_ns < 25000000u)
		return 0;
	last_ns = n;
	return 1;
}

static uint8_t *slot_next(uint32_t *slot) {
	*slot = (H->slot + 1) & 1;
	return pix + (size_t)*slot * SLOT_MAX;
}

static void publish(uint32_t slot, int w, int h) {
	H->slot = slot;
	H->w = (uint32_t)w;
	H->h = (uint32_t)h;
	atomic_fetch_add_explicit(&H->seq, 1, memory_order_release);
}

// ---- the keys and the mouse, from sy ----------------------------------------------

static char texts[8][64]; // SDL keeps a pointer to the text of a text event
static int textAt;

static void push(SDL_Event *e) {
	static __typeof__(&SDL_PushEvent) pushEvent;
	if (!pushEvent)
		pushEvent = SDLF(SDL_PushEvent);
	if (pushEvent)
		pushEvent(e);
}

static void line(SDL_Window *win, char *s) {
	SDL_WindowID id = SDLF(SDL_GetWindowID)(win);
	SDL_Event e;
	memset(&e, 0, sizeof e);
	float x = 0, y = 0;
	unsigned a = 0, b = 0, c = 0;
	switch (s[0]) {
	case 'k': // k d|u keycode mod
		if (sscanf(s + 4, "%u %u", &a, &b) < 1)
			return;
		e.type = s[2] == 'd' ? SDL_EVENT_KEY_DOWN : SDL_EVENT_KEY_UP;
		e.key.windowID = id;
		e.key.key = a;
		e.key.mod = (SDL_Keymod)b;
		e.key.down = s[2] == 'd';
		e.key.scancode = SDLF(SDL_GetScancodeFromKey)(a, NULL);
		push(&e);
		break;
	case 't': // t text
		snprintf(texts[textAt], sizeof texts[0], "%s", s + 2);
		e.type = SDL_EVENT_TEXT_INPUT;
		e.text.windowID = id;
		e.text.text = texts[textAt];
		textAt = (textAt + 1) % 8;
		push(&e);
		break;
	case 'm': // m x y
		if (sscanf(s + 2, "%f %f", &x, &y) != 2)
			return;
		e.type = SDL_EVENT_MOUSE_MOTION;
		e.motion.windowID = id;
		e.motion.x = x;
		e.motion.y = y;
		push(&e);
		break;
	case 'b': // b d|u button x y
		if (sscanf(s + 4, "%u %f %f", &a, &x, &y) != 3)
			return;
		e.type = s[2] == 'd' ? SDL_EVENT_MOUSE_BUTTON_DOWN : SDL_EVENT_MOUSE_BUTTON_UP;
		e.button.windowID = id;
		e.button.button = (Uint8)a;
		e.button.down = s[2] == 'd';
		e.button.clicks = 1;
		e.button.x = x;
		e.button.y = y;
		push(&e);
		break;
	case 'w': // w dy x y
		if (sscanf(s + 2, "%f %f %f", &y, &x, &e.wheel.mouse_y) < 1)
			return;
		e.type = SDL_EVENT_MOUSE_WHEEL;
		e.wheel.windowID = id;
		e.wheel.y = y;
		e.wheel.integer_y = (Sint32)y;
		e.wheel.mouse_x = x;
		push(&e);
		break;
	case 's': // s w h: the size the box in sy has room for
		if (sscanf(s + 2, "%u %u", &a, &b) == 2 && a > 0 && b > 0) {
			if (a * b * 4 > SLOT_MAX)
				return;
			SDLF(SDL_SetWindowSize)(win, (int)a, (int)b);
		}
		break;
	case 'q':
		e.type = SDL_EVENT_QUIT;
		push(&e);
		break;
	}
	(void)c;
}

static void input(SDL_Window *win) {
	if (in_fd < 0 || !win)
		return;
	for (;;) {
		ssize_t n = read(in_fd, inbuf + inlen, sizeof inbuf - 1 - inlen);
		if (n <= 0)
			break;
		inlen += (size_t)n;
		if (inlen >= sizeof inbuf - 1)
			inlen = 0; // a line too long: dropped
	}
	char *start = inbuf, *nl;
	inbuf[inlen] = 0;
	while ((nl = memchr(start, '\n', inlen - (size_t)(start - inbuf)))) {
		*nl = 0;
		line(win, start);
		start = nl + 1;
	}
	size_t rest = inlen - (size_t)(start - inbuf);
	memmove(inbuf, start, rest);
	inlen = rest;
}

// ---- OpenGL --------------------------------------------------------------------------

#define GL_RGBA 0x1908
#define GL_UNSIGNED_BYTE 0x1401
#define GL_PACK_ALIGNMENT 0x0D05
#define GL_PIXEL_PACK_BUFFER 0x88EB
#define GL_PIXEL_PACK_BUFFER_BINDING 0x88ED
#define GL_READ_FRAMEBUFFER 0x8CA8
#define GL_READ_FRAMEBUFFER_BINDING 0x8CAA
#define GL_READ_BUFFER 0x0C02
#define GL_BACK 0x0405

typedef void (*glReadPixels_t)(int, int, int, int, unsigned, unsigned, void *);
typedef void (*glGetIntegerv_t)(unsigned, int *);
typedef void (*glBind_t)(unsigned, unsigned);
typedef void (*glPixelStorei_t)(unsigned, int);
typedef void (*glReadBuffer_t)(unsigned);

static void grab_gl(SDL_Window *win) {
	static glReadPixels_t readPixels;
	static glGetIntegerv_t getIntegerv;
	static glBind_t bindBuffer, bindFramebuffer;
	static glPixelStorei_t pixelStorei;
	static glReadBuffer_t readBuffer;
	static uint8_t *tmp;
	static size_t tmpSize;
	if (!readPixels) {
		__typeof__(&SDL_GL_GetProcAddress) gp = SDLF(SDL_GL_GetProcAddress);
		readPixels = (glReadPixels_t)gp("glReadPixels");
		getIntegerv = (glGetIntegerv_t)gp("glGetIntegerv");
		bindBuffer = (glBind_t)gp("glBindBuffer");
		bindFramebuffer = (glBind_t)gp("glBindFramebuffer");
		pixelStorei = (glPixelStorei_t)gp("glPixelStorei");
		readBuffer = (glReadBuffer_t)gp("glReadBuffer");
		if (!readPixels || !getIntegerv)
			return;
	}
	int w = 0, h = 0;
	SDLF(SDL_GetWindowSizeInPixels)(win, &w, &h);
	if (w <= 0 || h <= 0 || (size_t)w * h * 4 > SLOT_MAX)
		return;
	size_t size = (size_t)w * h * 4;
	if (size > tmpSize) {
		free(tmp);
		tmp = malloc(size);
		tmpSize = tmp ? size : 0;
		if (!tmp)
			return;
	}
	int pack = 0, fb = 0, rb = 0, align = 4;
	getIntegerv(GL_PIXEL_PACK_BUFFER_BINDING, &pack);
	getIntegerv(GL_READ_FRAMEBUFFER_BINDING, &fb);
	getIntegerv(GL_READ_BUFFER, &rb);
	getIntegerv(GL_PACK_ALIGNMENT, &align);
	if (pack && bindBuffer)
		bindBuffer(GL_PIXEL_PACK_BUFFER, 0);
	if (fb && bindFramebuffer)
		bindFramebuffer(GL_READ_FRAMEBUFFER, 0);
	if (readBuffer)
		readBuffer(GL_BACK);
	if (pixelStorei)
		pixelStorei(GL_PACK_ALIGNMENT, 1);
	readPixels(0, 0, w, h, GL_RGBA, GL_UNSIGNED_BYTE, tmp);
	if (pixelStorei)
		pixelStorei(GL_PACK_ALIGNMENT, align);
	if (readBuffer)
		readBuffer((unsigned)rb);
	if (fb && bindFramebuffer)
		bindFramebuffer(GL_READ_FRAMEBUFFER, (unsigned)fb);
	if (pack && bindBuffer)
		bindBuffer(GL_PIXEL_PACK_BUFFER, (unsigned)pack);
	uint32_t slot;
	uint8_t *dst = slot_next(&slot);
	size_t row = (size_t)w * 4;
	for (int y = 0; y < h; y++) // OpenGL's rows go up: turn them over
		memcpy(dst + (size_t)y * row, tmp + (size_t)(h - 1 - y) * row, row);
	for (size_t i = 3; i < size; i += 4) // a window is never see-through
		dst[i] = 255;
	publish(slot, w, h);
}

bool SDL_GL_SwapWindow(SDL_Window *window) {
	REAL(SDL_GL_SwapWindow);
	setup();
	if (ready == 1) {
		input(window);
		if (due())
			grab_gl(window);
	}
	return real_SDL_GL_SwapWindow(window);
}

// ---- the window ----------------------------------------------------------------------

// SDL_CreateWindow: with no screen (the offscreen driver) the surface an
// OpenGL program draws on keeps the size the window was made with, so the
// window is made as big as a picture may be (4K) and then given the size the
// program asked for. The box in sy can then grow it to anything up to 4K.
SDL_Window *SDL_CreateWindow(const char *title, int w, int h, SDL_WindowFlags flags) {
	REAL(SDL_CreateWindow);
	setup();
	if (ready != 1 || !(flags & SDL_WINDOW_OPENGL))
		return real_SDL_CreateWindow(title, w, h, flags);
	SDL_Window *win = real_SDL_CreateWindow(title, 3840, 2160, flags);
	if (win)
		SDLF(SDL_SetWindowSize)(win, w, h);
	return win;
}

// ---- SDL's own renderer --------------------------------------------------------------

bool SDL_RenderPresent(SDL_Renderer *renderer) {
	REAL(SDL_RenderPresent);
	setup();
	if (ready == 1) {
		SDL_Window *win = SDLF(SDL_GetRenderWindow)(renderer);
		input(win);
		if (due()) {
			SDL_Surface *s = SDLF(SDL_RenderReadPixels)(renderer, NULL);
			if (s) {
				SDL_Surface *c = SDLF(SDL_ConvertSurface)(s, SDL_PIXELFORMAT_RGBA32);
				if (c && (size_t)c->w * c->h * 4 <= SLOT_MAX) {
					uint32_t slot;
					uint8_t *dst = slot_next(&slot);
					for (int y = 0; y < c->h; y++)
						memcpy(dst + (size_t)y * c->w * 4, (uint8_t *)c->pixels + (size_t)y * c->pitch, (size_t)c->w * 4);
					publish(slot, c->w, c->h);
				}
				if (c)
					SDLF(SDL_DestroySurface)(c);
				SDLF(SDL_DestroySurface)(s);
			}
		}
	}
	return real_SDL_RenderPresent(renderer);
}
