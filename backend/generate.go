package backend

//go:generate swag init -d ../cmd,.,../internal/starrycontrol -g apimain.go --output ../docs/api --instanceName api --exclude http/controller/admin
//go:generate swag init -d ../cmd,.,../internal/starrycontrol -g apimain.go --output ../docs/admin --instanceName admin --exclude http/controller/api
