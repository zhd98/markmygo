package main

import (
	"github.com/egoist/mygo/transfer"
)

// textData offers s as plain text plus a Markdown representation, which
// receivers that understand it prefer.
func textData(s string) transfer.Data {
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.Markdown, []byte(s)),
		transfer.Bytes(transfer.Text, []byte(s)),
	))
}

// htmlData offers an HTML fragment (with a plain-text twin).
func htmlData(fragment string) transfer.Data {
	return transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.HTML, []byte(fragment)),
		transfer.Bytes(transfer.Text, []byte(fragment)),
	))
}
