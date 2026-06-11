# clog
An **educational** implementation of a segmented log. 

> **NOTE**
> NOT SUITED FOR PRODUCTION

## How to get clog?
Run
```bash
go get github.com/RaphSku/clog
```
to fetch clog as a dependency.

## How to use clog?
Here is an example demonstrating how to use clog:
```go
func convertStringToBytes(s string) []byte {
	buf := new(bytes.Buffer)
	buf.WriteString(s)

	return buf.Bytes()
}

func main() {
	logDir := "./logs"
	logConfig := clog.LogConfig{
		MaxSegmentBytes: 64,
	}
	l, err := clog.NewLog(logDir, logConfig)
	if err != nil {
		fmt.Printf("failed to create a new log: %v\n", err)
		os.Exit(1)
	}

	data := convertStringToBytes("Hello World!")
	offset, err = l.Write(data)
	if err != nil {
		fmt.Printf("failed to write to log: %v\n", err)
		os.Exit(1)
	}

	data, err = l.Read(offset)
	if err != nil {
		fmt.Printf("failed to read from log: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Fetched the following message at offset %d: %s\n", offset, string(data))
}
```
