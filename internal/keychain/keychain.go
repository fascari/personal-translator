//go:build darwin

package keychain

import (
	"errors"

	gokeychain "github.com/keybase/go-keychain"
)

const (
	anyLabel       = ""
	anyAccessGroup = ""
)

type (
	Store struct {
		service string
	}
)

func New(service string) Store {
	return Store{service: service}
}

func (s Store) Fetch(account string) ([]byte, error) {
	data, err := gokeychain.GetGenericPassword(s.service, account, anyLabel, anyAccessGroup)
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, ErrNotFound
	}
	return data, nil
}

func (s Store) Save(account string, secret []byte) error {
	item := s.query(account)
	item.SetData(secret)

	err := gokeychain.AddItem(item)
	if !errors.Is(err, gokeychain.ErrorDuplicateItem) {
		return err
	}

	update := gokeychain.NewItem()
	update.SetData(secret)
	return gokeychain.UpdateItem(s.query(account), update)
}

func (s Store) Delete(account string) error {
	err := gokeychain.DeleteGenericPasswordItem(s.service, account)
	if errors.Is(err, gokeychain.ErrorItemNotFound) {
		return nil
	}
	if errors.Is(err, gokeychain.ErrorInvalidOwnerEdit) {
		return s.deleteFromAnotherBuild(account)
	}
	return err
}

func (s Store) query(account string) gokeychain.Item {
	item := gokeychain.NewItem()
	item.SetSecClass(gokeychain.SecClassGenericPassword)
	item.SetService(s.service)
	item.SetAccount(account)
	item.SetLabel(s.service)
	item.SetSynchronizable(gokeychain.SynchronizableNo)
	return item
}
