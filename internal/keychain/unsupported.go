//go:build !darwin || !cgo

package keychain

import "io"

const Supported = false

func (Native) Read(Item, bool) (string, error) { return "", ErrUnavailable }
func (Native) Save(Item, string, bool) error   { return ErrUnavailable }
func (Native) Delete(Item, bool) error         { return ErrUnavailable }

func (Native) Add(Item, string, bool) error { return ErrUnavailable }

func (Native) Lock(Item) (io.Closer, error)     { return nil, ErrUnavailable }
func (Native) Replace(Item, string, bool) error { return ErrUnavailable }
