module github.com/Gurux/gxserial-example-go

go 1.26.0

require (
	github.com/Gurux/gxcommon-go/v2 v2.0.1
	github.com/Gurux/gxserial-go/v2 v2.0.1
	golang.org/x/text v0.45.0
)

require golang.org/x/sys v0.47.0 // indirect

replace github.com/Gurux/gxserial-go/v2 => ../
