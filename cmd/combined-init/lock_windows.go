package main

import "errors"

func lockControl() (func(), error) {
	return nil, errors.New("combined deployment maintenance requires Linux")
}
