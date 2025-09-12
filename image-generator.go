package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
)

type Config struct {
	APIKey          string `json:"api_key"`
	APISecret       string `json:"api_secret"`
	AccessToken     string `json:"access_token"`
	AccessSecret    string `json:"access_secret"`
	Username        string `json:"username"`
	HfToken         string `json:"hf_token"`
	OpenRouterToken string `json:"openrouter_token"`
	GoogleAPIKey    string `json:"google_api_key"`
}

type GoogleResponse struct {
	Predictions []struct {
		BytesBase64Encoded string `json:"bytesBase64Encoded"`
	} `json:"predictions"`
}

func loadConfig() (Config, error) {
	var config Config
	data, err := os.ReadFile("config.json")
	if err != nil {
		return config, err
	}
	err = json.Unmarshal(data, &config)
	return config, err
}

func generateImage(prompt, outputFile, token string) error {
	url := "https://api-inference.huggingface.co/models/stabilityai/stable-diffusion-xl-base-1.0"
	payload := map[string]string{"inputs": prompt}
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "image/png")
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error: %s, body: %s", resp.Status, string(body))
	}

	out, err := os.Create(outputFile)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

func main() {
	if len(os.Args) != 3 {
		fmt.Println("Usage: image-generator \"prompt text\" output.png")
		os.Exit(1)
	}

	prompt := os.Args[1]
	outputFile := os.Args[2]

	config, err := loadConfig()
	if err != nil {
		fmt.Println("Error loading config:", err)
		os.Exit(1)
	}

	if config.HfToken == "" {
		fmt.Println("hf_token not found in config.json")
		os.Exit(1)
	}

	err = generateImage(prompt, outputFile, config.HfToken)
	if err != nil {
		fmt.Println("Error generating image:", err)
		os.Exit(1)
	}

	fmt.Println("Image generated successfully:", outputFile)
}
