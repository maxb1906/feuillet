package pdf

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5" //nolint:gosec // imposé par la norme PDF (gestionnaire de sécurité standard R2–R4)
	"crypto/rand"
	"crypto/rc4" //nolint:gosec // imposé par la norme PDF (fichiers anciens)
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
)

// ErrPassword signale un mot de passe absent ou incorrect.
var ErrPassword = errors.New("mot de passe incorrect ou requis")

var padding = []byte{0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41, 0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80, 0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A}

// security est l'état de déchiffrement d'un document.
type security struct {
	R, V            int
	key             []byte
	stmMethod       Name // V2 (RC4), AESV2, AESV3, Identity
	strMethod       Name
	encryptMetadata bool
	P               int32
	Owner           bool // authentifié avec le mot de passe propriétaire
}

func padPassword(pw []byte) []byte {
	out := make([]byte, 32)
	n := copy(out, pw)
	copy(out[n:], padding)
	return out
}

func rc4Crypt(key, data []byte) []byte {
	c, _ := rc4.NewCipher(key) //nolint:gosec
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out
}

// computeKey : algorithme 2 (R2–R4).
func computeKey(pw []byte, o []byte, p int32, id0 []byte, r, n int, encMeta bool) []byte {
	h := md5.New() //nolint:gosec
	h.Write(padPassword(pw))
	h.Write(o[:min(32, len(o))])
	var pb [4]byte
	binary.LittleEndian.PutUint32(pb[:], uint32(p))
	h.Write(pb[:])
	h.Write(id0)
	if r >= 4 && !encMeta {
		h.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
	}
	k := h.Sum(nil)
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s := md5.Sum(k[:n]) //nolint:gosec
			k = s[:]
		}
	}
	return k[:n]
}

// computeU : algorithmes 4 (R2) et 5 (R3+).
func computeU(key []byte, r int, id0 []byte) []byte {
	if r == 2 {
		return rc4Crypt(key, padding)
	}
	h := md5.New() //nolint:gosec
	h.Write(padding)
	h.Write(id0)
	x := rc4Crypt(key, h.Sum(nil))
	for i := 1; i <= 19; i++ {
		k := make([]byte, len(key))
		for j := range key {
			k[j] = key[j] ^ byte(i)
		}
		x = rc4Crypt(k, x)
	}
	return append(x, make([]byte, 16)...)
}

func ownerKey(ownerPw []byte, r, n int) []byte {
	s := md5.Sum(padPassword(ownerPw)) //nolint:gosec
	k := s[:]
	if r >= 3 {
		for i := 0; i < 50; i++ {
			s = md5.Sum(k) //nolint:gosec
			k = s[:]
		}
	}
	return k[:n]
}

// computeO : algorithme 3.
func computeO(ownerPw, userPw []byte, r, n int) []byte {
	k := ownerKey(ownerPw, r, n)
	x := rc4Crypt(k, padPassword(userPw))
	if r >= 3 {
		for i := 1; i <= 19; i++ {
			kk := make([]byte, len(k))
			for j := range k {
				kk[j] = k[j] ^ byte(i)
			}
			x = rc4Crypt(kk, x)
		}
	}
	return x
}

// hash2B : algorithme 2.B (R6), ou SHA-256 simple (R5).
func hash2B(pw, salt, udata []byte, r int) []byte {
	if len(pw) > 127 {
		pw = pw[:127]
	}
	h := sha256.New()
	h.Write(pw)
	h.Write(salt)
	h.Write(udata)
	k := h.Sum(nil)
	if r == 5 {
		return k
	}
	for round := 0; ; round++ {
		k1 := make([]byte, 0, 64*(len(pw)+len(k)+len(udata)))
		for i := 0; i < 64; i++ {
			k1 = append(k1, pw...)
			k1 = append(k1, k...)
			k1 = append(k1, udata...)
		}
		block, _ := aes.NewCipher(k[:16])
		e := make([]byte, len(k1))
		cipher.NewCBCEncrypter(block, k[16:32]).CryptBlocks(e, k1)
		mod := new(big.Int).Mod(new(big.Int).SetBytes(e[:16]), big.NewInt(3)).Int64()
		switch mod {
		case 0:
			s := sha256.Sum256(e)
			k = s[:]
		case 1:
			s := sha512.Sum384(e)
			k = s[:]
		default:
			s := sha512.Sum512(e)
			k = s[:]
		}
		if round >= 63 && int(e[len(e)-1]) <= round-32 {
			break
		}
	}
	return k[:32]
}

func aesNoPad(key, iv, data []byte, decrypt bool) []byte {
	block, _ := aes.NewCipher(key)
	out := make([]byte, len(data))
	if decrypt {
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
	} else {
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
	}
	return out
}

func strBytes(o Object) []byte {
	if s, ok := o.(String); ok {
		return s.Data
	}
	return nil
}

// newSecurity authentifie un document chiffré (mot de passe utilisateur ou propriétaire).
func newSecurity(enc Dict, id0 []byte, password string, resolve func(Object) Object) (*security, error) {
	if f := enc.Name("Filter"); f != "Standard" {
		return nil, fmt.Errorf("gestionnaire de sécurité non pris en charge : %s (certificat / DRM)", f)
	}
	v, _ := Num(resolve(enc["V"]))
	r, _ := Num(resolve(enc["R"]))
	p, _ := Num(resolve(enc["P"]))
	s := &security{V: int(v), R: int(r), P: int32(int64(p)), encryptMetadata: true, stmMethod: "V2", strMethod: "V2"}
	if b, ok := resolve(enc["EncryptMetadata"]).(bool); ok {
		s.encryptMetadata = b
	}
	length := 40
	if l, ok := Num(resolve(enc["Length"])); ok && l > 0 {
		length = int(l)
	}
	if s.V >= 4 {
		cf, _ := resolve(enc["CF"]).(Dict)
		method := func(n Name) Name {
			if n == "Identity" || n == "" {
				return "Identity"
			}
			if d, ok := resolve(cf[n]).(Dict); ok {
				m := d.Name("CFM")
				if l, ok := Num(resolve(d["Length"])); ok && s.V == 4 {
					if l <= 32 { // octets ou bits selon les générateurs
						length = int(l) * 8
					} else {
						length = int(l)
					}
				}
				if m == "None" || m == "" {
					return "Identity"
				}
				return m
			}
			return "Identity"
		}
		s.stmMethod, s.strMethod = method(enc.Name("StmF")), method(enc.Name("StrF"))
	}
	o, u := strBytes(resolve(enc["O"])), strBytes(resolve(enc["U"]))
	pw := []byte(password)
	if s.R >= 5 {
		oe, ue := strBytes(resolve(enc["OE"])), strBytes(resolve(enc["UE"]))
		if len(o) < 48 || len(u) < 48 {
			return nil, errors.New("dictionnaire de chiffrement AES-256 invalide")
		}
		if bytes.Equal(hash2B(pw, o[32:40], u[:48], s.R), o[:32]) && len(oe) >= 32 {
			s.key = aesNoPad(hash2B(pw, o[40:48], u[:48], s.R), make([]byte, 16), oe[:32], true) //nolint:gosec // IV nul imposé par ISO 32000-2 §7.6.4.3.3
			s.Owner = true
		} else if bytes.Equal(hash2B(pw, u[32:40], nil, s.R), u[:32]) && len(ue) >= 32 {
			s.key = aesNoPad(hash2B(pw, u[40:48], nil, s.R), make([]byte, 16), ue[:32], true) //nolint:gosec // IV nul imposé par ISO 32000-2 §7.6.4.3.3
		} else {
			return nil, ErrPassword
		}
		return s, nil
	}
	n := length / 8
	if s.R == 2 {
		n = 5
	}
	if n < 5 || n > 16 {
		n = 16
	}
	try := func(user []byte) []byte {
		k := computeKey(user, o, s.P, id0, s.R, n, s.encryptMetadata)
		uu := computeU(k, s.R, id0)
		cmp := 32
		if s.R >= 3 {
			cmp = 16
		}
		if len(u) >= cmp && bytes.Equal(uu[:cmp], u[:cmp]) {
			return k
		}
		return nil
	}
	if k := try(pw); k != nil {
		s.key = k
		return s, nil
	}
	// Mot de passe propriétaire : retrouver le mot de passe utilisateur (algorithme 7).
	ok := ownerKey(pw, s.R, n)
	x := append([]byte(nil), o[:min(32, len(o))]...)
	if s.R == 2 {
		x = rc4Crypt(ok, x)
	} else {
		for i := 19; i >= 0; i-- {
			kk := make([]byte, len(ok))
			for j := range ok {
				kk[j] = ok[j] ^ byte(i)
			}
			x = rc4Crypt(kk, x)
		}
	}
	if k := try(x); k != nil {
		s.key, s.Owner = k, true
		return s, nil
	}
	return nil, ErrPassword
}

func (s *security) objKey(ref Ref, aesMode bool) []byte {
	if s.R >= 5 {
		return s.key
	}
	k := append([]byte(nil), s.key...)
	k = append(k, byte(ref.Num), byte(ref.Num>>8), byte(ref.Num>>16), byte(ref.Gen), byte(ref.Gen>>8))
	if aesMode {
		k = append(k, 's', 'A', 'l', 'T')
	}
	sum := md5.Sum(k) //nolint:gosec
	return sum[:min(len(s.key)+5, 16)]
}

func (s *security) decrypt(ref Ref, data []byte, method Name) []byte {
	switch method {
	case "Identity":
		return data
	case "AESV2", "AESV3":
		if len(data) < 32 || len(data)%16 != 0 {
			if len(data) >= 16 && len(data)%16 == 0 {
				// IV seul ou données vides
			} else {
				return data
			}
		}
		k := s.objKey(ref, method == "AESV2")
		block, err := aes.NewCipher(k)
		if err != nil || len(data) < 16 {
			return data
		}
		iv, body := data[:16], data[16:]
		if len(body) == 0 {
			return nil
		}
		out := make([]byte, len(body))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, body)
		if p := int(out[len(out)-1]); p >= 1 && p <= 16 && p <= len(out) {
			out = out[:len(out)-p]
		}
		return out
	default:
		return rc4Crypt(s.objKey(ref, false), data)
	}
}

func (s *security) encrypt(ref Ref, data []byte, method Name) []byte {
	switch method {
	case "Identity":
		return data
	case "AESV2", "AESV3":
		k := s.objKey(ref, method == "AESV2")
		block, _ := aes.NewCipher(k)
		p := 16 - len(data)%16
		in := append(append([]byte(nil), data...), bytes.Repeat([]byte{byte(p)}, p)...)
		iv := make([]byte, 16)
		_, _ = rand.Read(iv)
		out := make([]byte, len(in))
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, in)
		return append(iv, out...)
	default:
		return rc4Crypt(s.objKey(ref, false), data)
	}
}

// decryptObject déchiffre récursivement les chaînes d'un objet.
func (s *security) decryptObject(ref Ref, o Object) Object {
	switch v := o.(type) {
	case String:
		return String{Data: s.decrypt(ref, v.Data, s.strMethod), Hex: v.Hex}
	case Array:
		out := make(Array, len(v))
		for i, x := range v {
			out[i] = s.decryptObject(ref, x)
		}
		return out
	case Dict:
		out := make(Dict, len(v))
		for k, x := range v {
			out[k] = s.decryptObject(ref, x)
		}
		return out
	}
	return o
}

// EncryptOptions règle le chiffrement à l'écriture.
type EncryptOptions struct {
	UserPassword  string
	OwnerPassword string
	Algorithm     string // aes256 (défaut), aes128, rc4-128
	// Permissions (P) ; vrai = autorisé.
	Print, Modify, Copy, Annotate bool
}

// newWriteSecurity prépare le dictionnaire /Encrypt et la clé.
func newWriteSecurity(o EncryptOptions, id0 []byte) (*security, Dict) {
	p := int32(-3904) // bits réservés à 1 (0xFFFFF0C0)
	if o.Print {
		p |= 1<<2 | 1<<11
	}
	if o.Modify {
		p |= 1<<3 | 1<<10
	}
	if o.Copy {
		p |= 1<<4 | 1<<9
	}
	if o.Annotate {
		p |= 1<<5 | 1<<8
	}
	owner := o.OwnerPassword
	if owner == "" {
		owner = o.UserPassword
	}
	switch o.Algorithm {
	case "aes128", "rc4-128":
		method := Name("AESV2")
		v, r := int64(4), int64(4)
		if o.Algorithm == "rc4-128" {
			method, v, r = "V2", 2, 3
		}
		O := computeO([]byte(owner), []byte(o.UserPassword), int(r), 16)
		k := computeKey([]byte(o.UserPassword), O, p, id0, int(r), 16, true)
		U := computeU(k, int(r), id0)
		s := &security{R: int(r), V: int(v), key: k, stmMethod: method, strMethod: method, encryptMetadata: true, P: p}
		d := Dict{"Filter": Name("Standard"), "V": v, "R": r, "O": String{Data: O, Hex: true}, "U": String{Data: U, Hex: true},
			"P": int64(p), "Length": int64(128)}
		if v == 4 {
			d["CF"] = Dict{"StdCF": Dict{"CFM": Name("AESV2"), "AuthEvent": Name("DocOpen"), "Length": int64(16)}}
			d["StmF"], d["StrF"] = Name("StdCF"), Name("StdCF")
		}
		return s, d
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	salts := make([]byte, 32)
	_, _ = rand.Read(salts)
	uvs, uks, ovs, oks := salts[0:8], salts[8:16], salts[16:24], salts[24:32]
	U := append(append(hash2B([]byte(o.UserPassword), uvs, nil, 6), uvs...), uks...)
	UE := aesNoPad(hash2B([]byte(o.UserPassword), uks, nil, 6), make([]byte, 16), key, false) //nolint:gosec // IV nul imposé par ISO 32000-2
	O := append(append(hash2B([]byte(owner), ovs, U, 6), ovs...), oks...)
	OE := aesNoPad(hash2B([]byte(owner), oks, U, 6), make([]byte, 16), key, false) //nolint:gosec // IV nul imposé par ISO 32000-2
	perms := make([]byte, 16)
	binary.LittleEndian.PutUint32(perms, uint32(p))
	copy(perms[4:], []byte{0xFF, 0xFF, 0xFF, 0xFF, 'T', 'a', 'd', 'b'})
	_, _ = rand.Read(perms[12:])
	block, _ := aes.NewCipher(key)
	block.Encrypt(perms, perms)
	s := &security{R: 6, V: 5, key: key, stmMethod: "AESV3", strMethod: "AESV3", encryptMetadata: true, P: p}
	d := Dict{"Filter": Name("Standard"), "V": int64(5), "R": int64(6), "Length": int64(256), "P": int64(p),
		"O": String{Data: O, Hex: true}, "U": String{Data: U, Hex: true}, "OE": String{Data: OE, Hex: true},
		"UE": String{Data: UE, Hex: true}, "Perms": String{Data: perms, Hex: true},
		"CF":   Dict{"StdCF": Dict{"CFM": Name("AESV3"), "AuthEvent": Name("DocOpen"), "Length": int64(32)}},
		"StmF": Name("StdCF"), "StrF": Name("StdCF")}
	return s, d
}
