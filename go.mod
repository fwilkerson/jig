module github.com/fwilkerson/jig

go 1.27.2

require (
	github.com/google/go-cmp v0.7.0
	golang.org/x/mod v0.44.0
	golang.org/x/net v0.65.0
)

require golang.org/x/tools v0.54.0 // indirect

tool github.com/fwilkerson/jig/cmd/style
