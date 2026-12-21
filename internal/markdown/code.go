// Package markdown recognizes code contexts in streamed messages.
package markdown

import "strings"

// InOpenCode reports whether the next byte would be inside a code fence or span.
func InOpenCode(s string) bool {
	var fenceChar byte
	fenceLen := 0
	inCode := 0
	atLineStart := true
	for i := 0; i < len(s); {
		if atLineStart && inCode == 0 {
			j := i
			for j < len(s) && j-i < 3 && s[j] == ' ' {
				j++
			}
			if j < len(s) && (s[j] == '`' || s[j] == '~') {
				ch := s[j]
				k := j
				for k < len(s) && s[k] == ch {
					k++
				}
				runLen := k - j
				if fenceLen == 0 && runLen >= 3 {
					fenceChar, fenceLen = ch, runLen
					nl := strings.IndexByte(s[i:], '\n')
					if nl < 0 {
						return true
					}
					i += nl + 1
					atLineStart = true
					continue
				}
				if fenceLen > 0 && ch == fenceChar && runLen >= fenceLen {
					rest := s[k:]
					nl := strings.IndexByte(rest, '\n')
					tail := rest
					if nl >= 0 {
						tail = rest[:nl]
					}
					if strings.TrimSpace(tail) == "" {
						fenceChar, fenceLen = 0, 0
						if nl < 0 {
							return false
						}
						i = k + nl + 1
						atLineStart = true
						continue
					}
				}
			}
		}
		if fenceLen > 0 {
			nl := strings.IndexByte(s[i:], '\n')
			if nl < 0 {
				return true
			}
			i += nl + 1
			atLineStart = true
			continue
		}
		if s[i] == '`' {
			k := i
			for k < len(s) && s[k] == '`' {
				k++
			}
			runLen := k - i
			if inCode == 0 {
				inCode = runLen
			} else if inCode == runLen {
				inCode = 0
			}
			i = k
			atLineStart = false
			continue
		}
		atLineStart = s[i] == '\n'
		i++
	}
	return fenceLen > 0 || inCode > 0
}
