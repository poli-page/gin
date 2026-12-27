package main

import (
	"testing"

	"github.com/gin-gonic/gin"
	polipagegin "github.com/poli-page/gin"
	polipage "github.com/poli-page/sdk-go"
	"github.com/stretchr/testify/assert"
)

// stubClient stores stub where ClientFrom reads the client, for a handler test
// without the middleware.
func stubClient(stub *polipage.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(polipagegin.ContextKey, stub)
		c.Next()
	}
}

func TestStubClient_IsWhatClientFromReturns(t *testing.T) {
	stub := testClient("http://127.0.0.1:0", demoTestKey)
	var got *polipage.Client
	r := gin.New()
	r.GET("/", stubClient(stub), func(c *gin.Context) { got = polipagegin.ClientFrom(c) })

	get(r, "/")

	assert.Same(t, stub, got)
}
