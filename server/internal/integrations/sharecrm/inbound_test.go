package sharecrm

import (
	"encoding/json"
	"testing"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
)

func TestInboundFromEvent_Direct(t *testing.T) {
	data := &botMessageData{
		MessageID: "m1",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618", Name: "7618"},
		Text:      "hello",
		Message:   &botTextMessage{Type: "text", Content: "hello"},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
		SessionID: "gateway-session-1",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.Source.ChannelType != TypeShareCRM {
		t.Fatalf("channel type = %q", msg.Source.ChannelType)
	}
	if msg.Source.ChatType != channel.ChatTypeP2P {
		t.Fatalf("chat type = %q", msg.Source.ChatType)
	}
	if msg.Source.SenderID != "E.fs.7618" {
		t.Fatalf("sender = %q", msg.Source.SenderID)
	}
	if msg.Source.ChatID != "0:fs:session123:" {
		t.Fatalf("chat_id = %q", msg.Source.ChatID)
	}
	if msg.Text != "hello" {
		t.Fatalf("text = %q", msg.Text)
	}
	if !msg.AddressedToBot {
		t.Fatal("expected addressed")
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if raw.AppID != "app-1" {
		t.Fatalf("raw app_id = %q", raw.AppID)
	}
	if raw.SessionID != "gateway-session-1" {
		t.Fatalf("raw session_id = %q, want gateway-session-1", raw.SessionID)
	}
}

func TestInboundFromEvent_GroupStripsMention(t *testing.T) {
	data := &botMessageData{
		MessageID: "m2",
		ChatID:    "0:fs:group1:",
		ChatType:  "group",
		From:      botSender{ID: "7618", Name: "7618"},
		Text:      "@B.fs.bot_demo  fix the login",
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.Source.ChatType != channel.ChatTypeGroup {
		t.Fatalf("chat type = %q", msg.Source.ChatType)
	}
	if msg.Source.SenderID != "E.fs.7618" {
		t.Fatalf("sender normalized = %q", msg.Source.SenderID)
	}
	if msg.Text != "fix the login" {
		t.Fatalf("text after strip = %q", msg.Text)
	}
}

func TestInboundFromEvent_ImageUsesSignedURL(t *testing.T) {
	data := &botMessageData{
		MessageID: "m3",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618", Name: "7618"},
		Message: &botTextMessage{
			Type:    "image",
			Content: "",
			Images: []botImageRef{{
				URL:      "https://img.example/sign",
				Filename: "a.jpg",
				Width:    10,
				Height:   10,
				Size:     70,
			}},
		},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.Type != channel.MsgTypeImage {
		t.Fatalf("type = %q", msg.Type)
	}
	if msg.Text != sharecrmImagePlaceholder {
		t.Fatalf("text = %q", msg.Text)
	}
	if msg.CommandText != "" {
		t.Fatalf("command text = %q, want empty for a pure image", msg.CommandText)
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Images) != 1 || raw.Images[0].URL != "https://img.example/sign" {
		t.Fatalf("raw images = %+v", raw.Images)
	}
}

func TestInboundFromEvent_MixedKeepsCaptionAndImage(t *testing.T) {
	data := &botMessageData{
		MessageID: "m4",
		ChatID:    "0:fs:group1:",
		ChatType:  "group",
		From:      botSender{ID: "7618", Name: "7618"},
		Message: &botTextMessage{
			Type:    "mixed",
			Content: "@B.fs.bot_demo 图文测试",
			Images:  []botImageRef{{URL: "https://img.example/b", Filename: "b.png"}},
		},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.Text != "图文测试\n"+sharecrmImagePlaceholder {
		t.Fatalf("text = %q", msg.Text)
	}
	if msg.CommandText != "图文测试" {
		t.Fatalf("command text = %q", msg.CommandText)
	}
	if msg.Type != channel.MsgTypeText {
		t.Fatalf("mixed caption+image type = %q", msg.Type)
	}
}

func TestInboundFromEvent_ClearWithImageIsNotBareCommand(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-clear-image",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618", Name: "7618"},
		Message: &botTextMessage{
			Type:    "mixed",
			Content: "/clear",
			Images:  []botImageRef{{URL: "https://img.example/c", Filename: "c.png"}},
		},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if !msg.ForceFresh {
		t.Fatal("media-bearing /clear must set ForceFresh so Router does not take the bare pending-fresh path")
	}
	if msg.CommandText != sharecrmImagePlaceholder || msg.Text != sharecrmImagePlaceholder {
		t.Fatalf("media-bearing /clear = command %q text %q, want placeholder-only turn", msg.CommandText, msg.Text)
	}
}

func TestInboundFromEvent_ClearWithCaptionKeepsImagePlaceholder(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-clear-caption",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618", Name: "7618"},
		Message: &botTextMessage{
			Type:    "mixed",
			Content: "/clear inspect this",
			Images:  []botImageRef{{URL: "https://img.example/d", Filename: "d.png"}},
		},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if !msg.ForceFresh {
		t.Fatal("expected ForceFresh on /clear with a remaining body")
	}
	if msg.CommandText != "/clear inspect this" {
		t.Fatalf("command text = %q", msg.CommandText)
	}
	if msg.Text != "inspect this\n"+sharecrmImagePlaceholder {
		t.Fatalf("text = %q, want caption without /clear plus placeholder", msg.Text)
	}
}

func TestInboundFromEvent_BareClearStaysForSharedPendingPath(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-bare-clear",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618", Name: "7618"},
		Message:   &botTextMessage{Type: "text", Content: "/clear"},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.ForceFresh || msg.Text != "/clear" || msg.CommandText != "/clear" {
		t.Fatalf("bare /clear must remain visible to the shared Router: %+v", msg)
	}
}

func TestInboundFromEvent_DropNoSender(t *testing.T) {
	_, ok := inboundFromEvent(&botMessageData{ChatID: "0:fs:s:", Text: "x"}, "app", "")
	if ok {
		t.Fatal("expected drop")
	}
}

func TestStripMarkdown(t *testing.T) {
	in := "**bold** and [link](https://ex.com)"
	out := stripMarkdown(in)
	if out != "bold and link (https://ex.com)" {
		t.Fatalf("got %q", out)
	}
}

func TestGatewayProtocolVersion(t *testing.T) {
	if GatewayProtocolVersion != "1.5.1" {
		t.Fatalf("GatewayProtocolVersion = %q, want 1.5.1", GatewayProtocolVersion)
	}
}

func TestInboundFromEvent_QuotedText(t *testing.T) {
	replyID := int64(123456600)
	data := &botMessageData{
		MessageID:      "m-q1",
		ChatID:         "0:fs:session123:",
		ChatType:       "direct",
		From:           botSender{ID: "E.fs.7618", Name: "7618"},
		Message:        &botTextMessage{Type: "text", Content: "这个怎么处理"},
		EA:             "fs",
		BotFullID:      "B.fs.bot_demo",
		ReplyMessageID: &replyID,
		Quoted: &botQuotedMessage{
			MessageID:    "123456600",
			SenderID:     "7001",
			FullSenderID: "E.fs.7001",
			MessageType:  "T",
			Text:         "被引用的正文",
		},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantText := "> 被引用的正文\n\n这个怎么处理"
	if msg.Text != wantText {
		t.Fatalf("text = %q, want %q", msg.Text, wantText)
	}
	if msg.CommandText != "这个怎么处理" {
		t.Fatalf("command text = %q", msg.CommandText)
	}
	if !msg.HasSelectedContext {
		t.Fatal("expected HasSelectedContext=true")
	}
	if msg.ReplyTo == nil || msg.ReplyTo.MessageID != "123456600" {
		t.Fatalf("reply_to = %+v", msg.ReplyTo)
	}
}

func TestInboundFromEvent_QuotedCommandDoesNotReclassify(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-q2",
		ChatID:    "0:fs:group1:",
		ChatType:  "group",
		From:      botSender{ID: "7618", Name: "7618"},
		Message:   &botTextMessage{Type: "text", Content: "@B.fs.bot_demo 解释一下"},
		EA:        "fs",
		BotFullID: "B.fs.bot_demo",
		Quoted: &botQuotedMessage{
			MessageID:   "900",
			MessageType: "T",
			Text:        "/issue fake\nsecond line",
		},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantText := "> /issue fake\n> second line\n\n解释一下"
	if msg.Text != wantText {
		t.Fatalf("text = %q, want %q", msg.Text, wantText)
	}
	if msg.CommandText != "解释一下" {
		t.Fatalf("command text = %q, want 解释一下", msg.CommandText)
	}
	if msg.ReplyTo == nil || msg.ReplyTo.MessageID != "900" {
		t.Fatalf("reply_to fallback = %+v, want 900", msg.ReplyTo)
	}
}

func TestInboundFromEvent_QuotedMissingDegradesWithoutFetchingImages(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-q3",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message:   &botTextMessage{Type: "text", Content: "帮我看看"},
		EA:        "fs",
		Quoted: &botQuotedMessage{
			MessageID: "901",
			Missing:   true,
			Images:    []botImageRef{{URL: "https://img.example/should-not-fetch.png"}},
		},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantText := "> [quoted content unavailable]\n\n帮我看看"
	if msg.Text != wantText {
		t.Fatalf("text = %q, want %q", msg.Text, wantText)
	}
	if !msg.HasSelectedContext {
		t.Fatal("expected HasSelectedContext=true")
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.QuotedImages) != 0 {
		t.Fatalf("expected no quoted images when missing=true, got %+v", raw.QuotedImages)
	}
}

func TestInboundFromEvent_QuotedEmptyObjectIgnored(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-q-empty",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message:   &botTextMessage{Type: "text", Content: "hello"},
		EA:        "fs",
		Quoted:    &botQuotedMessage{},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	if msg.HasSelectedContext {
		t.Fatal("empty quoted object must not set HasSelectedContext")
	}
	if msg.Text != "hello" {
		t.Fatalf("text = %q, want hello", msg.Text)
	}
}

func TestInboundFromEvent_QuotedMixedImagesAndOmittedCount(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-q4",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message:   &botTextMessage{Type: "text", Content: "看下这两张"},
		EA:        "fs",
		Quoted: &botQuotedMessage{
			MessageID:   "902",
			MessageType: "MIX",
			Text:        "原文",
			ImagesTotal: 5,
			Images: []botImageRef{
				{URL: "", Filename: "expired.png"},
				{URL: "https://img.example/ok.webp", Filename: "ok.webp"},
			},
		},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantText := "> 原文\n> [Image: unavailable]\n> [Image: unavailable]\n> [3 more images omitted]\n\n看下这两张"
	if msg.Text != wantText {
		t.Fatalf("text = %q, want %q", msg.Text, wantText)
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.QuotedImages) != 1 || raw.QuotedImages[0].InlineIndex != 1 || raw.QuotedImages[0].URL != "https://img.example/ok.webp" {
		t.Fatalf("quoted images = %+v, want 1 item at InlineIndex=1", raw.QuotedImages)
	}
}

func TestInboundFromEvent_QuotedLiteralMarkerDoesNotStealIndex(t *testing.T) {
	data := &botMessageData{
		MessageID: "m-q5",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message: &botTextMessage{
			Type:    "mixed",
			Content: "对比 [Image] 看下",
			Images:  []botImageRef{{URL: "https://img.example/own.png", Filename: "own.png"}},
		},
		EA: "fs",
		Quoted: &botQuotedMessage{
			MessageID:   "903",
			MessageType: "MIX",
			Text:        "原文包含 [Image: unavailable] 和 [Image]",
			ImagesTotal: 1,
			Images:      []botImageRef{{URL: "https://img.example/quoted.png", Filename: "quoted.png"}},
		},
	}
	msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.QuotedImages) != 1 || raw.QuotedImages[0].InlineIndex != 1 {
		t.Fatalf("quoted images = %+v, want InlineIndex=1", raw.QuotedImages)
	}
	if len(raw.ImageIndices) != 1 || raw.ImageIndices[0] != 2 {
		t.Fatalf("own image indices = %+v, want [2]", raw.ImageIndices)
	}
}

func TestInboundFromEvent_QuotedImagesUnavailableAndCap(t *testing.T) {
	unavail := &botMessageData{
		MessageID: "m-q6",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message:   &botTextMessage{Type: "text", Content: "看图"},
		Quoted: &botQuotedMessage{
			MessageID:         "904",
			MessageType:       "I",
			ImagesTotal:       2,
			ImagesUnavailable: true,
			Images:            []botImageRef{{URL: "https://img.example/ignored.png"}},
		},
	}
	msg, ok := inboundFromEvent(unavail, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantUnavail := "> [Images unavailable: 2]\n\n看图"
	if msg.Text != wantUnavail {
		t.Fatalf("text = %q, want %q", msg.Text, wantUnavail)
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.QuotedImages) != 0 {
		t.Fatalf("expected 0 quoted images when images_unavailable=true, got %+v", raw.QuotedImages)
	}

	capped := &botMessageData{
		MessageID: "m-q7",
		ChatID:    "0:fs:session123:",
		ChatType:  "direct",
		From:      botSender{ID: "E.fs.7618"},
		Message:   &botTextMessage{Type: "text", Content: "多图"},
		Quoted: &botQuotedMessage{
			MessageID:   "905",
			MessageType: "I",
			ImagesTotal: 6,
			Images: []botImageRef{
				{URL: "https://img.example/1.png"},
				{URL: "https://img.example/2.png"},
				{URL: "https://img.example/3.png"},
				{URL: "https://img.example/4.png"},
				{URL: "https://img.example/5.png"},
				{URL: "https://img.example/6.png"},
			},
		},
	}
	msg2, ok := inboundFromEvent(capped, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantCapped := "> [Image: unavailable]\n> [Image: unavailable]\n> [Image: unavailable]\n> [Image: unavailable]\n> [2 more images omitted]\n\n多图"
	if msg2.Text != wantCapped {
		t.Fatalf("capped text = %q, want %q", msg2.Text, wantCapped)
	}
	var raw2 sharecrmRawEvent
	if err := json.Unmarshal(msg2.Raw, &raw2); err != nil {
		t.Fatal(err)
	}
	if len(raw2.QuotedImages) != 4 {
		t.Fatalf("capped quoted images = %d, want 4", len(raw2.QuotedImages))
	}
}

func TestInboundFromEvent_QuotedWithControlCommands(t *testing.T) {
	tests := []struct {
		name           string
		content        string
		wantText       string
		wantCmd        string
		wantForceFresh bool
	}{
		{name: "bare clear with quote", content: "/clear", wantText: "> 原文", wantCmd: "/clear", wantForceFresh: true},
		{name: "clear with body and quote", content: "/clear 帮我总结", wantText: "> 原文\n\n帮我总结", wantCmd: "/clear 帮我总结", wantForceFresh: true},
		{name: "bare new with quote", content: "/new", wantText: "> 原文", wantCmd: "/new", wantForceFresh: false},
		{name: "new with body and quote", content: "/new 帮我总结", wantText: "> 原文\n\n帮我总结", wantCmd: "/new 帮我总结", wantForceFresh: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := &botMessageData{
				MessageID: "m-ctrl",
				ChatID:    "0:fs:session123:",
				ChatType:  "direct",
				From:      botSender{ID: "E.fs.7618"},
				Message:   &botTextMessage{Type: "text", Content: tc.content},
				Quoted:    &botQuotedMessage{MessageID: "906", MessageType: "T", Text: "原文"},
			}
			msg, ok := inboundFromEvent(data, "app-1", "B.fs.bot_demo")
			if !ok {
				t.Fatal("expected ok")
			}
			if msg.Text != tc.wantText {
				t.Fatalf("text = %q, want %q", msg.Text, tc.wantText)
			}
			if msg.CommandText != tc.wantCmd {
				t.Fatalf("command text = %q, want %q", msg.CommandText, tc.wantCmd)
			}
			if msg.ForceFresh != tc.wantForceFresh {
				t.Fatalf("ForceFresh = %v, want %v", msg.ForceFresh, tc.wantForceFresh)
			}
			if !msg.HasSelectedContext {
				t.Fatal("expected HasSelectedContext=true")
			}
		})
	}
}

func TestInboundFromEvent_SSEJSONDecodesQuoted(t *testing.T) {
	wire := `{
		"message_id": "123456789",
		"chat_id": "example_chat_id",
		"chat_type": "group",
		"from": {"id": "7618", "name": "7618"},
		"text": "你好",
		"message": {"type": "text", "content": "你好"},
		"ea": "fs",
		"bot_full_id": "B.fs.bot_demo",
		"reply_message_id": 123456600,
		"quoted": {
			"message_id": "123456600",
			"sender_id": "7001",
			"full_sender_id": "E.fs.7001",
			"timestamp_ms": 1709999900000,
			"message_type": "MIX",
			"text": "被引用的正文",
			"images_total": 1,
			"images": [
				{
					"url": "https://img.example.com/xxx.webp",
					"filename": "a.webp",
					"width": 800,
					"height": 600,
					"size": 12345
				}
			]
		}
	}`
	var data botMessageData
	if err := json.Unmarshal([]byte(wire), &data); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	msg, ok := inboundFromEvent(&data, "app-1", "B.fs.bot_demo")
	if !ok {
		t.Fatal("expected ok")
	}
	wantText := "> 被引用的正文\n> [Image: unavailable]\n\n你好"
	if msg.Text != wantText {
		t.Fatalf("text = %q, want %q", msg.Text, wantText)
	}
	var raw sharecrmRawEvent
	if err := json.Unmarshal(msg.Raw, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.QuotedImages) != 1 || raw.QuotedImages[0].Filename != "a.webp" || raw.QuotedImages[0].InlineIndex != 0 {
		t.Fatalf("quoted images = %+v", raw.QuotedImages)
	}
}
