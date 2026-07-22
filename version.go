package main

import "encoding/json"

func configuredProductVersion() string {
	var config struct {
		Info struct {
			ProductVersion string `json:"productVersion"`
		} `json:"info"`
	}
	if err := json.Unmarshal(wailsConfig, &config); err != nil || config.Info.ProductVersion == "" {
		return "0.0.0"
	}
	return config.Info.ProductVersion
}
