package M3u8Downloader

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	lineParameterPattern = regexp.MustCompile(`([a-zA-Z-]+)=("[^"]+"|[^",]+)`)
)

type (
	CryptMethod string
)

// parseLines 按行来解析m3u8文件
func parseLines(lines []string) (*M3u8, error) {
	var (
		i       = 0
		lineLen = len(lines)
		m3u8    = &M3u8{}
		key     *Key
		seg     *Segment
	)
	for ; i < lineLen; i++ {
		//TrimSpace返回字符串s的一个片段，去掉Unicode定义的所有前导和尾随空格。
		line := strings.TrimSpace(lines[i])
		if i == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
			if "#EXTM3U" != line {
				return nil, errorMap[InvalidM3u8Exception]
			}
			continue
		}
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "#EXT-X-STREAM-INF:"):
			if i+1 >= lineLen {
				return nil, errorMap[InvalidM3u8Exception]
			}
			i++
			uri := strings.TrimSpace(lines[i])
			if uri != "" {
				m3u8.MasterPlaylistURIs = append(m3u8.MasterPlaylistURIs, uri)
			}
			continue
		case !strings.HasPrefix(line, "#"):
			seg = new(Segment)
			seg.URI = line
			m3u8.Segments = append(m3u8.Segments, seg)
			seg.Key = key
			continue
		case strings.HasPrefix(line, "#EXT-X-KEY"):
			params := parseLineParameters(line)
			if len(params) == 0 {
				return nil, errorMap[InvalidEXT_X_KEY]
			}
			key = new(Key)
			method := CryptMethod(params["METHOD"])
			if method != "" && method != CryptMethodAES && method != CryptMethodNONE {
				return nil, errorMap[InvalidEXT_X_KEYMethod]
			}
			key.Method = method
			key.URI = params["URI"]
			key.IV = params["IV"]
		default:
			continue
		}
	}
	return m3u8, nil
}

func parseLineParameters(line string) map[string]string {
	r := lineParameterPattern.FindAllStringSubmatch(line, -1)
	params := make(map[string]string)
	for _, arr := range r {
		params[arr[1]] = strings.Trim(arr[2], "\"")
	}
	return params
}

func decodeAESIV(iv, key []byte, blockSize int) ([]byte, error) {
	if len(iv) == 0 {
		if len(key) < blockSize {
			return nil, fmt.Errorf("invalid key length %d for IV fallback", len(key))
		}
		return key[:blockSize], nil
	}

	ivStr := string(iv)
	if strings.HasPrefix(strings.ToLower(ivStr), "0x") {
		hexStr := ivStr[2:]
		if len(hexStr)%2 != 0 {
			hexStr = "0" + hexStr
		}
		decoded, err := hex.DecodeString(hexStr)
		if err != nil {
			return nil, fmt.Errorf("invalid hex IV: %w", err)
		}
		if len(decoded) > blockSize {
			return nil, fmt.Errorf("hex IV length %d exceeds block size %d", len(decoded), blockSize)
		}
		padded := make([]byte, blockSize)
		copy(padded[blockSize-len(decoded):], decoded)
		return padded, nil
	}

	if len(iv) < blockSize {
		return nil, fmt.Errorf("invalid IV length %d: need at least %d bytes", len(iv), blockSize)
	}
	return iv[:blockSize], nil
}

func AES128Encrypt(origData, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	blockSize := block.BlockSize()
	ivBytes, err := decodeAESIV(iv, key, blockSize)
	if err != nil {
		return nil, err
	}
	origData = pkcs5Padding(origData, blockSize)
	blockMode := cipher.NewCBCEncrypter(block, ivBytes)
	crypted := make([]byte, len(origData))
	blockMode.CryptBlocks(crypted, origData)
	return crypted, nil
}

func AES128Decrypt(crypted, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	blockSize := block.BlockSize()
	if len(crypted) == 0 || len(crypted)%blockSize != 0 {
		return nil, fmt.Errorf("invalid ciphertext length %d: must be a positive multiple of %d", len(crypted), blockSize)
	}
	ivBytes, err := decodeAESIV(iv, key, blockSize)
	if err != nil {
		return nil, err
	}
	blockMode := cipher.NewCBCDecrypter(block, ivBytes)
	origData := make([]byte, len(crypted))
	blockMode.CryptBlocks(origData, crypted)
	return pkcs5UnPaddingSafe(origData, blockSize)
}

func pkcs5Padding(cipherText []byte, blockSize int) []byte {
	padding := blockSize - len(cipherText)%blockSize
	padText := bytes.Repeat([]byte{byte(padding)}, padding)
	return append(cipherText, padText...)
}

func pkcs5UnPaddingSafe(origData []byte, blockSize int) ([]byte, error) {
	length := len(origData)
	if length == 0 {
		return nil, errors.New("cannot unpad empty plaintext")
	}
	unPadding := int(origData[length-1])
	if unPadding <= 0 || unPadding > blockSize || unPadding > length {
		return nil, fmt.Errorf("invalid PKCS5 padding size %d", unPadding)
	}
	for i := length - unPadding; i < length; i++ {
		if origData[i] != byte(unPadding) {
			return nil, errors.New("corrupted PKCS5 padding bytes")
		}
	}
	return origData[:length-unPadding], nil
}

func pkcs5UnPadding(origData []byte) []byte {
	length := len(origData)
	if length == 0 {
		return origData
	}
	unPadding := int(origData[length-1])
	if unPadding <= 0 || unPadding > length {
		return origData
	}
	return origData[:(length - unPadding)]
}
