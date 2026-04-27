package network

import "crypto/cipher"

type cfb8 struct {
	block   cipher.Block
	shift   []byte
	out     []byte
	decrypt bool
}

// NewCFB8Encrypter returns an 8-bit CFB stream cipher whose initial
// shift register is iv. iv must equal block.BlockSize().
func NewCFB8Encrypter(block cipher.Block, iv []byte) cipher.Stream {
	return newCFB8(block, iv, false)
}

// NewCFB8Decrypter is the receive-side counterpart to NewCFB8Encrypter.
// CFB8 decryption uses the block cipher's encrypt operation: the
// feedback path is identical to the encrypt direction, only the XOR
// inputs differ.
func NewCFB8Decrypter(block cipher.Block, iv []byte) cipher.Stream {
	return newCFB8(block, iv, true)
}

func newCFB8(block cipher.Block, iv []byte, decrypt bool) *cfb8 {
	blockSize := block.BlockSize()
	if len(iv) != blockSize {
		panic("network: CFB8 IV length must equal block size")
	}
	stream := &cfb8{
		block:   block,
		shift:   make([]byte, blockSize),
		out:     make([]byte, blockSize),
		decrypt: decrypt,
	}
	copy(stream.shift, iv)
	return stream
}

func (stream *cfb8) XORKeyStream(dst, src []byte) {
	if len(dst) < len(src) {
		panic("network: CFB8 dst smaller than src")
	}
	last := len(stream.shift) - 1
	for i, inputByte := range src {
		stream.block.Encrypt(stream.out, stream.shift)
		outputByte := inputByte ^ stream.out[0]
		// CFB8 always shifts the ciphertext byte into the register;
		// when decrypting that byte is the input, when encrypting it
		// is the freshly computed output.
		feedbackByte := outputByte
		if stream.decrypt {
			feedbackByte = inputByte
		}
		dst[i] = outputByte
		copy(stream.shift, stream.shift[1:])
		stream.shift[last] = feedbackByte
	}
}
