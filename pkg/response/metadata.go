package response

import "github.com/gin-gonic/gin"

const metadataKey = "astracode.response.metadata"

// ResponseMetadata carries internal diagnostics without inspecting response data.
type ResponseMetadata struct {
	AppCode             int
	Panicked            bool
	Stream              bool
	StreamOutcome       string
	onStreamEstablished func()
}

func Metadata(c *gin.Context) *ResponseMetadata {
	if value, ok := c.Get(metadataKey); ok {
		return value.(*ResponseMetadata)
	}
	value := &ResponseMetadata{}
	c.Set(metadataKey, value)
	return value
}

// OnStreamEstablished installs internal transport accounting, never response data.
func OnStreamEstablished(c *gin.Context, callback func()) { Metadata(c).onStreamEstablished = callback }
func StreamEstablished(c *gin.Context) {
	if callback := Metadata(c).onStreamEstablished; callback != nil {
		callback()
	}
}
