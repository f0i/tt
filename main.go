package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/michimani/gotwi"
	"github.com/michimani/gotwi/media/upload"
	mediatypes "github.com/michimani/gotwi/media/upload/types"
	"github.com/michimani/gotwi/tweet/managetweet"
	"github.com/michimani/gotwi/tweet/managetweet/types"
	"github.com/michimani/gotwi/user/userlookup"
	userlookuptypes "github.com/michimani/gotwi/user/userlookup/types"
)

func usage() {
	fmt.Println("Usage: tweet-scheduler [options] [directory]")
	fmt.Println("")
	fmt.Println("Options:")
	flag.PrintDefaults()
	fmt.Println("")
	fmt.Println("Directory: Path to the tweet directory (default: tweets)")
	fmt.Println("")
	fmt.Println("The tweet file format:")
	fmt.Println("---")
	fmt.Println("2025-09-12 09:00")
	fmt.Println("status: ready")
	fmt.Println("key: tweet1")
	fmt.Println("")
	fmt.Println("Tweet content here...")
	fmt.Println("---")
}

type Config struct {
	APIKey          string `json:"api_key"`
	APISecret       string `json:"api_secret"`
	AccessToken     string `json:"access_token"`
	AccessSecret    string `json:"access_secret"`
	Username        string `json:"username"`
	HfToken         string `json:"hf_token"`
	OpenRouterToken string `json:"openrouter_token"`
}

type TweetBlock struct {
	Date     time.Time
	Status   string
	Key      string
	Text     string
	Media    string
	ReplyTo  string
	Id       string
	Url      string
	FilePath string
}

func parseTweetFile(filename string, loc *time.Location) ([]TweetBlock, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	content := string(data)
	blocks := strings.Split(content, "\n---\n")
	var tweets []TweetBlock
	for _, block := range blocks {
		if strings.TrimSpace(block) == "" {
			continue
		}
		tweet := parseBlock(block, loc)
		tweets = append(tweets, tweet)
	}
	return tweets, nil
}

func parseTweetDir(dir string, loc *time.Location) ([]TweetBlock, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var allTweets []TweetBlock
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".txt") {
			continue
		}
		filename := filepath.Join(dir, entry.Name())
		tweets, err := parseTweetFile(filename, loc)
		if err != nil {
			return nil, err
		}
		for i := range tweets {
			tweets[i].FilePath = filename
		}
		allTweets = append(allTweets, tweets...)
	}
	return allTweets, nil
}

func parseBlock(block string, loc *time.Location) TweetBlock {
	lines := strings.Split(block, "\n")
	tweet := TweetBlock{}
	if len(lines) > 0 {
		dateStr := strings.TrimSpace(lines[0])
		if t, err := time.ParseInLocation("2006-01-02 15:04", dateStr, loc); err == nil {
			tweet.Date = t
		}
		lines = lines[1:]
	}
	var currentKey string
	var currentValue strings.Builder
	var text strings.Builder
	isText := false
	for _, line := range lines {
		originalLine := line
		line = strings.TrimSpace(line)
		if !isText && strings.Contains(line, ":") && !strings.HasPrefix(originalLine, " ") && !strings.HasPrefix(originalLine, "\t") {
			// new key
			if currentKey != "" {
				setField(&tweet, currentKey, strings.TrimSpace(currentValue.String()))
			}
			parts := strings.SplitN(line, ":", 2)
			currentKey = strings.TrimSpace(parts[0])
			currentValue.Reset()
			if len(parts) > 1 {
				currentValue.WriteString(strings.TrimSpace(parts[1]))
			}
		} else if line == "" {
			// empty line
			if currentKey != "" {
				setField(&tweet, currentKey, strings.TrimSpace(currentValue.String()))
				currentKey = ""
			}
		} else {
			// text
			isText = true
			text.WriteString(originalLine + "\n")
		}
	}
	if currentKey != "" {
		setField(&tweet, currentKey, strings.TrimSpace(currentValue.String()))
	}
	if text.Len() > 0 {
		tweet.Text = strings.TrimSpace(text.String())
	}
	return tweet
}

func setField(tweet *TweetBlock, key, value string) {
	switch key {
	case "status":
		tweet.Status = value
	case "key":
		tweet.Key = value
	case "media":
		tweet.Media = value
	case "reply_to":
		tweet.ReplyTo = value
	case "id":
		tweet.Id = value
	case "url":
		tweet.Url = value
	}
}

func postTweet(client *gotwi.Client, text string, replyToID *string, mediaPath string, tweetDir string) (*types.CreateOutput, error) {
	input := &types.CreateInput{
		Text: &text,
	}
	if replyToID != nil {
		input.Reply = &types.CreateInputReply{
			InReplyToTweetID: *replyToID,
		}
	}
	if mediaPath != "" {
		mediaID, err := uploadMedia(client, mediaPath, tweetDir)
		if err != nil {
			return nil, err
		}
		input.Media = &types.CreateInputMedia{
			MediaIDs: []string{mediaID},
		}
	}
	return managetweet.Create(context.Background(), client, input)
}

func uploadMedia(client *gotwi.Client, mediaPath string, tweetDir string) (string, error) {
	filePath := filepath.Join(tweetDir, mediaPath)
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	// Detect media type, for simplicity assume jpeg
	mediaType := "image/jpeg"
	if strings.HasSuffix(filePath, ".png") {
		mediaType = "image/png"
	} else if strings.HasSuffix(filePath, ".gif") {
		mediaType = "image/gif"
	} else if strings.HasSuffix(filePath, ".mp4") {
		mediaType = "video/mp4"
	}
	// Initialize
	initInput := &mediatypes.InitializeInput{
		TotalBytes: len(data),
		MediaType:  mediatypes.MediaType(mediaType),
	}
	initRes, err := upload.Initialize(context.Background(), client, initInput)
	if err != nil {
		return "", err
	}
	mediaID := initRes.Data.MediaID
	// Append
	appendInput := &mediatypes.AppendInput{
		MediaID:      mediaID,
		SegmentIndex: 0,
		Media:        bytes.NewReader(data),
	}
	_, err = upload.Append(context.Background(), client, appendInput)
	if err != nil {
		return "", err
	}
	// Finalize
	finalizeInput := &mediatypes.FinalizeInput{
		MediaID: mediaID,
	}
	_, err = upload.Finalize(context.Background(), client, finalizeInput)
	if err != nil {
		return "", err
	}
	return mediaID, nil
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

func saveConfig(config Config) error {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile("config.json", data, 0600)
}

func promptCredentials() Config {
	fmt.Println("To use this tool, you need X API credentials.")
	fmt.Println("1. Go to https://developer.twitter.com/en/portal/dashboard")
	fmt.Println("2. Create a new app or use an existing one.")
	fmt.Println("3. In the app settings, note the API Key, API Key Secret, Access Token, and Access Token Secret.")
	fmt.Println("4. Ensure your app has 'Read and Write' permissions.")
	fmt.Println("")

	scanner := bufio.NewScanner(os.Stdin)
	config := Config{}

	fmt.Print("Enter X API Key: ")
	scanner.Scan()
	config.APIKey = strings.TrimSpace(scanner.Text())

	fmt.Print("Enter X API Secret: ")
	scanner.Scan()
	config.APISecret = strings.TrimSpace(scanner.Text())

	fmt.Print("Enter X Access Token: ")
	scanner.Scan()
	config.AccessToken = strings.TrimSpace(scanner.Text())

	fmt.Print("Enter X Access Secret: ")
	scanner.Scan()
	config.AccessSecret = strings.TrimSpace(scanner.Text())

	fmt.Print("Enter X Username: ")
	scanner.Scan()
	config.Username = strings.TrimSpace(scanner.Text())

	return config
}

func main() {
	flag.Usage = usage
	tz := flag.String("z", "", "Timezone (e.g., Europe/Berlin)")
	u := flag.String("u", "", "Username")
	flag.Parse()
	tweetDir := "tweets"
	args := flag.Args()
	if len(args) > 0 {
		tweetDir = args[0]
	}

	var loc *time.Location
	if *tz != "" {
		var err error
		loc, err = time.LoadLocation(*tz)
		if err != nil {
			log.Printf("Invalid timezone: %v", err)
			return
		}
	} else {
		loc = time.Local
	}

	config, err := loadConfig()
	if err != nil {
		fmt.Println("Config file not found or invalid. Please enter your X credentials.")
		config = promptCredentials()
		err = saveConfig(config)
		if err != nil {
			log.Println("Failed to save config:", err)
			return
		}
		fmt.Println("Config saved to config.json")
	}

	if *u != "" {
		config.Username = *u
		err = saveConfig(config)
		if err != nil {
			log.Println("Failed to save config:", err)
		}
	}

	if config.APIKey == "" || config.APISecret == "" || config.AccessToken == "" || config.AccessSecret == "" {
		fmt.Println("Incomplete config. Please update config.json or re-run to enter credentials.")
		return
	}

	// Set env vars for gotwi
	os.Setenv("GOTWI_API_KEY", config.APIKey)
	os.Setenv("GOTWI_API_KEY_SECRET", config.APISecret)

	client, err := gotwi.NewClient(&gotwi.NewClientInput{
		AuthenticationMethod: gotwi.AuthenMethodOAuth1UserContext,
		OAuthToken:           config.AccessToken,
		OAuthTokenSecret:     config.AccessSecret,
	})
	if err != nil {
		log.Println(err)
		return
	}

	// Get username
	var username string
	if config.Username != "" {
		username = config.Username
	} else {
		log.Printf("Calling API: GetMe")
		userInput := &userlookuptypes.GetMeInput{}
		userRes, err := userlookup.GetMe(context.Background(), client, userInput)
		if err != nil {
			log.Println(err)
			return
		}
		username = *userRes.Data.Username
		config.Username = username
		err = saveConfig(config)
		if err != nil {
			log.Println("Failed to save config:", err)
		}
	}

	tweets, err := parseTweetDir(tweetDir, loc)
	if err != nil {
		log.Println(err)
		return
	}

	// Output current date/time and task counts
	now := time.Now().In(loc).Format("2006-01-02 15:04:05 -0700 MST")
	pending := 0
	sent := 0
	for _, t := range tweets {
		if t.Status == "sent" {
			sent++
		} else if t.Status == "ready" {
			pending++
		}
	}
	fmt.Printf("Current date/time: %s\n", now)
	fmt.Printf("Pending tasks: %d\n", pending)
	fmt.Printf("Sent tasks: %d\n", sent)

	keyToID := make(map[string]string)
	// Load existing sent tweets' IDs
	for _, t := range tweets {
		if t.Status == "sent" && t.Id != "" {
			keyToID[t.Key] = t.Id
		}
	}

	for i, t := range tweets {
		if t.Status != "ready" || t.Date.After(time.Now().In(loc)) {
			continue
		}
		var replyID *string
		if t.ReplyTo != "" {
			if id, ok := keyToID[t.ReplyTo]; ok {
				replyID = &id
			} else {
				log.Printf("Could not find tweet ID for key '%s' to reply to", t.ReplyTo)
				continue
			}
		}
		if len(t.Text) > 50 {
			log.Printf("Calling API: CreateTweet with text: %s...", t.Text[:50])
		} else {
			log.Printf("Calling API: CreateTweet with text: %s", t.Text)
		}
		res, err := postTweet(client, t.Text, replyID, t.Media, tweetDir)
		if err != nil {
			log.Println(err)
			continue
		}
		tweets[i].Status = "sent"
		tweets[i].Id = *res.Data.ID
		tweets[i].Url = fmt.Sprintf("https://x.com/%s/status/%s", username, *res.Data.ID)
		keyToID[t.Key] = *res.Data.ID
		log.Printf("Posted: %s", tweets[i].Url)
	}

	// Group tweets by file
	tweetMap := make(map[string][]TweetBlock)
	for _, t := range tweets {
		tweetMap[t.FilePath] = append(tweetMap[t.FilePath], t)
	}

	// Write back to original files
	for file, ts := range tweetMap {
		err = writeTweetFile(file, ts)
		if err != nil {
			log.Println(err)
		}
	}
}

func writeTweetFile(filename string, tweets []TweetBlock) error {
	var content strings.Builder
	for _, t := range tweets {
		content.WriteString("---\n")
		content.WriteString(t.Date.Format("2006-01-02 15:04") + "\n")
		if t.Status != "" {
			content.WriteString(fmt.Sprintf("status: %s\n", t.Status))
		}
		if t.Key != "" {
			content.WriteString(fmt.Sprintf("key: %s\n", t.Key))
		}
		if t.Media != "" {
			content.WriteString(fmt.Sprintf("media: %s\n", t.Media))
		}
		if t.ReplyTo != "" {
			content.WriteString(fmt.Sprintf("reply_to: %s\n", t.ReplyTo))
		}
		if t.Id != "" {
			content.WriteString(fmt.Sprintf("id: %s\n", t.Id))
		}
		if t.Url != "" {
			content.WriteString(fmt.Sprintf("url: %s\n", t.Url))
		}
		if t.Text != "" {
			content.WriteString("\n" + t.Text + "\n")
		}
	}
	return os.WriteFile(filename, []byte(content.String()), 0644)
}
