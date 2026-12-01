package utils

import (
	"fmt"
	"testing"
)

func TestGetJSONKeys(t *testing.T) {
	var jsonStr = `
	{
		"Name": "test",
		"TableName": "test",
		"TemplateID": "test",
		"TemplateInfo": "test",
		"Limit": 0
}`
	keys, err := GetJSONKeys(jsonStr)
	if err != nil {
		t.Fatalf("GetJSONKeys 返回错误: %v", err)
	}
	if len(keys) != 5 {
		t.Errorf("应解析出 5 个 key，实际 %d 个: %v", len(keys), keys)
		return
	}
	if keys[0] != "Name" {
		t.Errorf("第 1 个 key 应为 Name，实际 %q", keys[0])
		return
	}
	if keys[1] != "TableName" {
		t.Errorf("第 2 个 key 应为 TableName，实际 %q", keys[1])
		return
	}
	if keys[2] != "TemplateID" {
		t.Errorf("第 3 个 key 应为 TemplateID，实际 %q", keys[2])
		return
	}
	if keys[3] != "TemplateInfo" {
		t.Errorf("第 4 个 key 应为 TemplateInfo，实际 %q", keys[3])
		return
	}
	if keys[4] != "Limit" {
		t.Errorf("第 5 个 key 应为 Limit，实际 %q", keys[4])
		return
	}

	fmt.Println(keys)
}
