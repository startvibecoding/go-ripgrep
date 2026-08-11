//go:build amd64

#include "textflag.h"

// func indexByte2SSE42(b []byte, c1, c2 byte) int
//
// Scans 16 bytes at a time using SSE2 byte compares. SSE4.2 CPUs necessarily
// support these instructions. Full-vector loads are guarded by the remaining
// length check; the tail is handled scalarly.
TEXT ·indexByte2SSE42(SB), NOSPLIT, $0-40
	MOVQ b_base+0(FP), DI
	MOVQ b_len+8(FP), SI
	MOVBQZX c1+24(FP), AX
	MOVBQZX c2+25(FP), CX

	// Broadcast each byte into an XMM register using SSE2 instructions.
	MOVQ AX, X0
	PUNPCKLBW X0, X0
	PSHUFLW $0, X0, X0
	PSHUFD $0, X0, X0

	MOVQ CX, X1
	PUNPCKLBW X1, X1
	PSHUFLW $0, X1, X1
	PSHUFD $0, X1, X1

	XORQ DX, DX

loop:
	MOVQ SI, R9
	SUBQ DX, R9
	CMPQ R9, $16
	JL trailing

	MOVOU (DI)(DX*1), X2
	PCMPEQB X0, X2
	MOVOU (DI)(DX*1), X3
	PCMPEQB X1, X3
	POR X3, X2
	PMOVMSKB X2, R8
	TESTL R8, R8
	JZ next_block

	BSFL R8, R8
	ADDQ R8, DX
	MOVQ DX, ret+32(FP)
	RET

next_block:
	ADDQ $16, DX
	JMP loop

trailing:
	CMPQ DX, SI
	JE not_found

trail_loop:
	MOVB (DI)(DX*1), R8
	CMPB R8, AX
	JE found_trail
	CMPB R8, CX
	JE found_trail
	ADDQ $1, DX
	CMPQ DX, SI
	JL trail_loop

not_found:
	MOVQ $-1, ret+32(FP)
	RET

found_trail:
	MOVQ DX, ret+32(FP)
	RET
