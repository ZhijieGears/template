package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"os"

	"github.com/ZhijieGears/template/internal/describe"
)

func main() {
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<30)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var v any
		data, err := base64.StdEncoding.DecodeString(in.Text())
		if err == nil {
			v, err = describe.File(data)
		}
		if err != nil {
			v = map[string]string{"error": err.Error()}
		}
		if err := out.Encode(v); err != nil {
			panic(err)
		}
	}
	if err := in.Err(); err != nil {
		panic(err)
	}
}
