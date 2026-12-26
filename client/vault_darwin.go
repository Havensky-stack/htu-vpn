//go:build darwin && cgo

package main

import (
	"errors"

	keychain "github.com/keybase/go-keychain"

	"EasierConnect/core/gateway"
)

type macVault struct{ service string }

func systemVault() vault { return macVault{"com.github.havensky-stack.htu-vpn"} }

func (v macVault) query() keychain.Item {
	item := keychain.NewItem()
	item.SetSecClass(keychain.SecClassGenericPassword)
	item.SetService(v.service)
	item.SetAccount(gateway.Address)
	item.SetSynchronizable(keychain.SynchronizableNo)
	return item
}
func (v macVault) load() ([]byte, error) {
	item := v.query()
	item.SetMatchLimit(keychain.MatchLimitOne)
	item.SetReturnData(true)
	results, err := keychain.QueryItem(item)
	if err != nil || len(results) == 0 {
		return nil, err
	}
	return results[0].Data, nil
}
func (v macVault) save(data []byte) error {
	item := v.query()
	item.SetLabel("HTU VPN")
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	item.SetData(data)
	return keychain.AddItem(item)
}
func (v macVault) forget() error {
	err := keychain.DeleteItem(v.query())
	if errors.Is(err, keychain.ErrorItemNotFound) {
		return nil
	}
	return err
}
