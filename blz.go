package main

import (
	_ "embed"
	"strconv"
	"strings"
)

type BlzInfo struct {
	Blz            string
	Name           string
	Location       string
	Bic            string
	ChecksumMethod string
	RdhAddress     string
	PinTanAddress  string
	RdhVersion     string
	PinTanVersion  int
}

type BlzInfos map[string]*BlzInfo

//go:embed blz.properties
var blz string

func GetBlzInfos() BlzInfos {
	res := make(BlzInfos)

	lines := strings.SplitSeq(blz, "\n")
	for line := range lines {

		keyValues := strings.SplitN(line, "=", 2)
		if len(keyValues) < 2 {
			continue
		}
		values := strings.Split(keyValues[1], "|")
		ptv, err := strconv.Atoi(getValue(values, 7))
		if err != nil {
			continue
		}

		tmp := BlzInfo{
			Blz:            keyValues[0],
			Name:           getValue(values, 0),
			Location:       getValue(values, 1),
			Bic:            getValue(values, 2),
			ChecksumMethod: getValue(values, 3),
			RdhAddress:     getValue(values, 4),
			PinTanAddress:  getValue(values, 5),
			RdhVersion:     getValue(values, 6),
			PinTanVersion:  ptv,
		}
		res[keyValues[0]] = &tmp
	}
	return res
}

func getValue(cols []string, idx int) string {
	if cols == nil || idx >= len(cols) {
		return ""
	}
	return cols[idx]
}
