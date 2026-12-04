//go:build !windows

package sign

// List : la signature par carte n'existe que sous Windows (CNG).
func List() ([]*Cert, error) { return nil, ErrUnsupported }

// Open : idem.
func Open(string) (*Credential, *Cert, func(), error) { return nil, nil, nil, ErrUnsupported }
