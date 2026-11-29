"""A tiny x86-64 assembler: only the instructions the bricks need.

Code goes into `code`. Fixed texts go into a read-only data area after the code,
and writable space (variables, lists, the heap) lives in a separate empty area.
Labels name places in any of the three; link() turns them into real addresses.
"""
import struct

RAX, RCX, RDX, RBX, RSP, RBP, RSI, RDI = range(8)
R8, R9, R10, R11, R12, R13, R14, R15 = range(8, 16)
XMM0, XMM1, XMM2 = 0, 1, 2

# Conditions for jump_if()
BELOW, NOT_BELOW, EQUAL, NOT_EQUAL, NOT_ABOVE, ABOVE = 0x2, 0x3, 0x4, 0x5, 0x6, 0x7
NEGATIVE, NOT_NEGATIVE, LESS, NOT_LESS, NOT_GREATER, GREATER = 0x8, 0x9, 0xC, 0xD, 0xE, 0xF

ALU = {"add": (0x01, 0), "or": (0x09, 1), "and": (0x21, 4), "sub": (0x29, 5),
       "xor": (0x31, 6), "cmp": (0x39, 7), "test": (0x85, None)}
DECIMAL_MATHS = {"add": 0x58, "mul": 0x59, "sub": 0x5C, "div": 0x5E}


class Asm:
    def __init__(self):
        self.code = bytearray()
        self.labels = {}       # label -> position in code
        self.data = {}         # label -> fixed bytes (read-only)
        self.space = {}        # label -> size in bytes (writable, starts as zeros)
        self.jumps = []        # (position of a 4-byte distance, label)
        self.addresses = []    # (position of an 8-byte address, label)
        self.texts = {}        # text -> its data label, so each text is stored once
        self.text_log = []     # every text asked for, in order (so the compiler knows which line used which)
        self.count = 0
        self.pieces = []       # (start, end) of each library routine: left out of the program when nothing uses it
        self.stops = set()     # positions right after a ret or a jump that always jumps (nothing runs on into them)

    # ---- labels, texts and space ----

    def new_label(self, hint="here"):
        self.count += 1
        return f"{hint}_{self.count}"

    def label(self, name):
        self.labels[name] = len(self.code)

    def text(self, s):
        """A fixed text, stored as: 8-byte length, the bytes, a zero byte."""
        self.text_log.append(s)
        if s not in self.texts:
            raw = s.encode()
            self.texts[s] = self.new_label("text")
            self.data[self.texts[s]] = struct.pack("<Q", len(raw)) + raw + b"\0"
        return self.texts[s]

    def number(self, value):
        """A fixed 8-byte decimal number."""
        label = self.new_label("decimal")
        self.data[label] = struct.pack("<d", value)
        return label

    def reserve(self, size, hint="space"):
        label = self.new_label(hint)
        self.space[label] = size
        return label

    # ---- encoding helpers ----

    def emit(self, *parts):
        for part in parts:
            self.code += bytes([part]) if isinstance(part, int) else part

    def template(self, pattern, fills):
        """Lay down a frozen brick from the brick book: hex bytes with holes, like
        '48 B8 <text:text> E8 ->write_text'.
          <name:text>     the 8-byte address of a text (fills[name] is the text's label)
          <name:address>  the 8-byte address of the label in fills[name] (a place in space, or code)
          <name:jump>     the 4-byte distance to the label in fills[name] (after a jump or call opcode)
          <name:n1|n4|n8> the number in fills[name], 1, 4 or 8 bytes
          ->routine       the 4-byte distance to a library routine
          @name           the label in fills[name] is here"""
        for part in pattern.split():
            if part.startswith("@"):
                self.label(fills[part[1:]])
            elif part.startswith("->") or part.endswith(":jump>"):
                jumps_always = self.code[-1:] == b"\xe9"
                self.jumps.append((len(self.code), part[2:] if part.startswith("->") else fills[part[1:-6]]))
                self.emit(bytes(4))
                if jumps_always:
                    self.stops.add(len(self.code))          # nothing runs on into what follows (as jump() notes)
            elif part.startswith("<"):
                name, kind = part[1:-1].split(":")
                if kind in ("text", "address"):
                    self.addresses.append((len(self.code), fills[name]))
                    self.emit(bytes(8))
                else:
                    self.emit(struct.pack({"n1": "<b", "n4": "<i", "n8": "<q"}[kind], fills[name]))
            else:
                self.emit(int(part, 16))

    def rex(self, wide, reg, rm, force=False):
        value = 0x40 | (8 if wide else 0) | (4 if reg & 8 else 0) | (1 if rm & 8 else 0)
        if value != 0x40 or force:
            self.emit(value)

    def reg_reg(self, opcode, reg, rm, wide=True, prefix=b""):
        self.emit(prefix)
        self.rex(wide, reg, rm)
        self.emit(opcode, 0xC0 | (reg & 7) << 3 | (rm & 7))

    def reg_mem(self, opcode, reg, base, offset, wide=True, force_rex=False):
        """reg together with the memory at [base + offset]."""
        self.rex(wide, reg, base, force_rex)
        self.emit(opcode, 0x80 | (reg & 7) << 3 | (base & 7))
        if base & 7 == RSP:
            self.emit(0x24)              # rsp and r12 need one extra byte
        self.emit(struct.pack("<i", offset))

    # ---- moving numbers around ----

    def set(self, reg, value):
        """reg = a fixed number."""
        if 0 <= value < 2**32:
            self.rex(False, 0, reg)
            self.emit(0xB8 + (reg & 7), struct.pack("<I", value))
        elif -2**31 <= value < 0:
            self.rex(True, 0, reg)
            self.emit(0xC7, 0xC0 | (reg & 7), struct.pack("<i", value))
        else:
            self.rex(True, 0, reg)
            self.emit(0xB8 + (reg & 7), struct.pack("<q", value))

    def address(self, reg, label):
        """reg = the address of a label."""
        self.rex(True, 0, reg)
        self.emit(0xB8 + (reg & 7))
        self.addresses.append((len(self.code), label))
        self.emit(bytes(8))

    def mov(self, dst, src):
        self.reg_reg(0x89, src, dst)

    def load(self, reg, base, offset=0):
        self.reg_mem(0x8B, reg, base, offset)

    def store(self, base, offset, reg):
        self.reg_mem(0x89, reg, base, offset)

    def load_byte(self, reg, base, offset=0):
        self.reg_mem(b"\x0f\xb6", reg, base, offset)

    def store_byte(self, base, offset, reg):
        self.reg_mem(0x88, reg, base, offset, wide=False, force_rex=True)

    def lea(self, reg, base, offset):
        self.reg_mem(0x8D, reg, base, offset)

    def push(self, reg):
        self.rex(False, 0, reg)
        self.emit(0x50 + (reg & 7))

    def pop(self, reg):
        self.rex(False, 0, reg)
        self.emit(0x58 + (reg & 7))

    def copy_bytes(self):
        """Copy rcx bytes from [rsi] to [rdi]."""
        self.emit(0xF3, 0xA4)

    def compare_bytes(self):
        """Compare rcx bytes at [rsi] and [rdi]; EQUAL if they all match."""
        self.emit(0xF3, 0xA6)

    # ---- whole-number maths ----

    def op(self, name, dst, src):
        """add / sub / and / or / xor / cmp / test, register with register."""
        self.reg_reg(ALU[name][0], src, dst)

    def op_n(self, name, dst, n):
        """add / sub / and / or / xor / cmp, register with a fixed number."""
        self.rex(True, 0, dst)
        self.emit(0x81, 0xC0 | ALU[name][1] << 3 | (dst & 7), struct.pack("<i", n))

    def multiply(self, dst, src):
        self.reg_reg(b"\x0f\xaf", dst, src)

    def multiply_wide(self, reg):
        """rdx:rax = rax x reg, unsigned, all 128 bits (so a divide after it can't overflow)."""
        self.reg_reg(0xF7, 4, reg)

    def divide(self, reg, signed=False):
        """rax = rdx:rax / reg, rdx = what's left over."""
        self.reg_reg(0xF7, 7 if signed else 6, reg)

    def sign_extend(self):
        """rdx = all ones if rax is negative, else zero (ready for a signed divide)."""
        self.emit(0x48, 0x99)

    def negate(self, reg):
        self.reg_reg(0xF7, 3, reg)

    def shift_left(self, reg, n):
        self.reg_reg(0xC1, 4, reg)
        self.emit(n)

    def shift_right_cl(self, reg):
        """reg >>= cl (unsigned)."""
        self.reg_reg(0xD3, 5, reg)

    def shift_right(self, reg, n):
        self.reg_reg(0xC1, 5, reg)
        self.emit(n)

    # ---- decimal maths (on xmm registers) ----

    def to_xmm(self, xmm, reg):
        self.reg_reg(b"\x0f\x6e", xmm, reg, prefix=b"\x66")

    def from_xmm(self, reg, xmm):
        self.reg_reg(b"\x0f\x7e", xmm, reg, prefix=b"\x66")

    def decimal_maths(self, name, dst, src):
        """ADD F2 0F 58, SUB F2 0F 5C, MUL F2 0F 59, DIV F2 0F 5E."""
        self.reg_reg(bytes([0x0F, DECIMAL_MATHS[name]]), dst, src, wide=False, prefix=b"\xf2")

    def whole_to_decimal(self, xmm, reg):
        self.reg_reg(b"\x0f\x2a", xmm, reg, prefix=b"\xf2")

    def decimal_to_whole(self, reg, xmm):
        """Drops everything after the point."""
        self.reg_reg(b"\x0f\x2c", reg, xmm, prefix=b"\xf2")

    def round_decimal(self, dst, src, mode):
        """mode: 0 nearest, 1 down, 2 up, 3 towards zero."""
        self.reg_reg(b"\x0f\x3a\x0b", dst, src, wide=False, prefix=b"\x66")
        self.emit(mode)

    def compare_decimals(self, a, b):
        """Sets BELOW / EQUAL / ABOVE."""
        self.reg_reg(b"\x0f\x2e", a, b, wide=False, prefix=b"\x66")

    # ---- jumps and calls ----

    def jump_to(self, opcode, label):
        self.emit(opcode)
        self.jumps.append((len(self.code), label))
        self.emit(bytes(4))

    def jump(self, label):
        self.jump_to(0xE9, label)
        self.stops.add(len(self.code))

    def jump_if(self, condition, label):
        self.jump_to(bytes([0x0F, 0x80 + condition]), label)

    def call(self, label):
        """CALL E8 [distance]"""
        self.jump_to(0xE8, label)

    def ret(self):
        """RETURN C3"""
        self.emit(0xC3)
        self.stops.add(len(self.code))

    def syscall(self):
        self.emit(0x0F, 0x05)

    # ---- more instructions, for drawing and windows (bitwin, the Wayland client, the drawing routines) ----

    def call_reg(self, reg):
        """CALL reg: call the routine whose address is in reg (FF /2)."""
        self.reg_reg(0xFF, 2, reg, wide=False)

    def jump_reg(self, reg):
        """JMP reg (FF /4)."""
        self.reg_reg(0xFF, 4, reg, wide=False)
        self.stops.add(len(self.code))

    def load32(self, reg, base, offset=0):
        """reg = the 4 bytes at [base + offset], zero-extended."""
        self.reg_mem(0x8B, reg, base, offset, wide=False)

    def load32_signed(self, reg, base, offset=0):
        """reg = the 4 bytes at [base + offset], sign-extended (MOVSXD)."""
        self.reg_mem(0x63, reg, base, offset)

    def store32(self, base, offset, reg):
        """The low 4 bytes of reg go to [base + offset]."""
        self.reg_mem(0x89, reg, base, offset, wide=False)

    def load16(self, reg, base, offset=0):
        """reg = the 2 bytes at [base + offset], zero-extended (MOVZX)."""
        self.reg_mem(b"\x0f\xb7", reg, base, offset)

    def store16(self, base, offset, reg):
        """The low 2 bytes of reg go to [base + offset]."""
        self.emit(0x66)
        self.reg_mem(0x89, reg, base, offset, wide=False)

    def shift_left_cl(self, reg):
        """reg <<= cl."""
        self.reg_reg(0xD3, 4, reg)

    def shift_right_signed(self, reg, n):
        """reg >>= n, keeping the sign (SAR)."""
        self.reg_reg(0xC1, 7, reg)
        self.emit(n)

    def shift_right_signed_cl(self, reg):
        """reg >>= cl, keeping the sign (SAR)."""
        self.reg_reg(0xD3, 7, reg)

    def multiply_n(self, dst, src, n):
        """dst = src x a fixed number (IMUL r64, r/m64, imm32)."""
        self.reg_reg(0x69, dst, src)
        self.emit(struct.pack("<i", n))

    def move_if(self, condition, dst, src):
        """dst = src only if the condition holds (CMOVcc)."""
        self.reg_reg(bytes([0x0F, 0x40 + condition]), dst, src)

    def load_decimal(self, xmm, base, offset=0):
        """xmm = the 8-byte decimal at [base + offset] (MOVSD)."""
        self.emit(0xF2)
        self.reg_mem(b"\x0f\x10", xmm, base, offset, wide=False)

    def store_decimal(self, base, offset, xmm):
        """The decimal in xmm goes to [base + offset] (MOVSD)."""
        self.emit(0xF2)
        self.reg_mem(b"\x0f\x11", xmm, base, offset, wide=False)

    def copy_decimal(self, dst, src):
        """xmm dst = xmm src (MOVAPD)."""
        self.reg_reg(b"\x0f\x28", dst, src, wide=False, prefix=b"\x66")

    def square_root(self, dst, src):
        """xmm dst = the square root of xmm src (SQRTSD)."""
        self.reg_reg(b"\x0f\x51", dst, src, wide=False, prefix=b"\xf2")

    def decimal_to_whole_rounded(self, reg, xmm):
        """reg = xmm rounded to the nearest whole number (CVTSD2SI)."""
        self.reg_reg(b"\x0f\x2d", reg, xmm, prefix=b"\xf2")

    # glspace.py
    def decimal_max(self, dst, src):
        """xmm dst = the larger of dst and src (MAXSD F2 0F 5F)."""
        self.reg_reg(b"\x0f\x5f", dst, src, wide=False, prefix=b"\xf2")

    def decimal_min(self, dst, src):
        """xmm dst = the smaller of dst and src (MINSD F2 0F 5D)."""
        self.reg_reg(b"\x0f\x5d", dst, src, wide=False, prefix=b"\xf2")

    def load16_signed(self, reg, base, offset=0):
        """reg = the 2 bytes at [base + offset], sign-extended (MOVSX r64, m16: REX.W 0F BF)."""
        self.reg_mem(b"\x0f\xbf", reg, base, offset)

    def fill_dwords(self):
        """Store eax into rcx 4-byte places from [rdi] on (REP STOSD F3 AB)."""
        self.emit(0xF3, 0xAB)

    # paint.py
    def fill_bytes(self):
        """Store al into rcx bytes from [rdi] on (REP STOSB F3 AA)."""
        self.emit(0xF3, 0xAA)

    def decimal_and(self, dst, src):
        """xmm dst = the bits of dst and src (ANDPD 66 0F 54), e.g. with 0x7FFF... for the size of a decimal."""
        self.reg_reg(b"\x0f\x54", dst, src, wide=False, prefix=b"\x66")

    def decimal_clear(self, xmm):
        """xmm = 0, also ending its tie to earlier sums so the CPU need not wait for them (XORPD 66 0F 57)."""
        self.reg_reg(b"\x0f\x57", xmm, xmm, wide=False, prefix=b"\x66")

    # ---- putting it together ----

    def piece(self, brick, split=False):
        """Add a library routine (a brick of the runtime) as a piece prune() may leave out.
        split: the brick writes many routines one after another; each becomes a piece of its own. A routine
        starts at a label right after a ret or an always-jump, so no code runs on from one into the next."""
        start = len(self.code)
        brick(self)
        end = len(self.code)
        if end <= start:
            return
        cuts = [start]
        if split:
            cuts += sorted({at for at in self.labels.values() if start < at < end and at in self.stops})
        self.pieces += zip(cuts, cuts[1:] + [end])

    def prune(self):
        """Leave out every library routine nothing in the program can reach, and the fixed texts only they used.
        The program itself (everything not added with piece()) is the root; a routine is kept when the program,
        or a routine kept, jumps to, calls or takes the address of one of its labels. Returns the bytes saved."""
        pieces = sorted(self.pieces)
        if not pieces:
            return 0

        def owner(at):
            lo, hi = 0, len(pieces) - 1
            while lo <= hi:
                mid = (lo + hi) // 2
                s, e = pieces[mid]
                if at < s:
                    hi = mid - 1
                elif at >= e:
                    lo = mid + 1
                else:
                    return mid
            return None

        refs = {}                                      # piece (or None: the program) -> labels it refers to
        for at, name in self.jumps + self.addresses:
            refs.setdefault(owner(at), set()).add(name)
        home = {name: owner(at) for name, at in self.labels.items()}
        keep, todo = set(), list(refs.get(None, ()))
        while todo:
            p = home.get(todo.pop())
            if p is not None and p not in keep:
                keep.add(p)
                todo.extend(refs.get(p, ()))
        drop = [pieces[k] for k in range(len(pieces)) if k not in keep]
        if not drop:
            return 0

        def gone(at):
            k = owner(at)
            return k is not None and k not in keep

        def moved(at):                                 # where a kept position lands once the dropped bytes are out
            return at - sum(e - s for s, e in drop if e <= at)

        before = len(self.code)
        code = bytearray()
        last = 0
        for s, e in drop:
            code += self.code[last:s]
            last = e
        code += self.code[last:]
        self.code = code
        self.labels = {n: moved(at) for n, at in self.labels.items() if not gone(at)}
        self.jumps = [(moved(at), n) for at, n in self.jumps if not gone(at)]
        self.addresses = [(moved(at), n) for at, n in self.addresses if not gone(at)]
        self.pieces = [(moved(s), moved(s) + e - s) for k, (s, e) in enumerate(pieces) if k in keep]
        used = {n for _, n in self.jumps + self.addresses}
        saved_data = sum(len(raw) for n, raw in self.data.items() if n not in used)
        self.data = {n: raw for n, raw in self.data.items() if n in used}
        self.texts = {t: n for t, n in self.texts.items() if n in used}
        return before - len(self.code) + saved_data

    def link(self, code_address, space_address):
        """Fill in every address and distance. Returns (code + data bytes, size of the space)."""
        where = {name: code_address + at for name, at in self.labels.items()}
        data = b""
        for name, raw in self.data.items():
            where[name] = code_address + len(self.code) + len(data)
            data += raw
        size = 0
        for name, length in self.space.items():
            where[name] = space_address + size
            size += (length + 15) // 16 * 16
        code = bytearray(self.code)
        for at, name in self.jumps:
            code[at:at + 4] = struct.pack("<i", where[name] - (code_address + at + 4))
        for at, name in self.addresses:
            code[at:at + 8] = struct.pack("<Q", where[name])
        return bytes(code) + data, size
