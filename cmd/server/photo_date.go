package main

import (
	"encoding/json"
	"errors"
	"github.com/hanxi/cups-web/docconvert/photopdf"
	"os"
)

func photoDateFromFile(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return photopdf.ReadDate(f)
}

func parsePhotoDates(raw string, count int) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 4096 {
		return nil, errors.New("照片日期参数过长")
	}
	var values []*string
	if err := json.Unmarshal([]byte(raw), &values); err != nil || len(values) != count {
		return nil, errors.New("照片日期必须与图片数量一一对应")
	}
	dates := make([]string, len(values))
	for i, value := range values {
		if value == nil || (*value != "" && !photopdf.ValidDate(*value)) {
			return nil, errors.New("照片日期格式必须为 YYYY-MM-DD")
		}
		dates[i] = *value
	}
	return dates, nil
}

func resolvedPhotoDate(path string, enabled bool, dates []string, index int) string {
	if !enabled {
		return ""
	}
	if index < len(dates) {
		return dates[index]
	}
	return photoDateFromFile(path)
}
