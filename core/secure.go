package core

import "crypto/subtle"

// SecureEqual 恒定时间比较两段文本，避免按字节提前返回泄露内容。
func SecureEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
