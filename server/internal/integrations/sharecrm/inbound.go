package sharecrm

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/multica-ai/multica/server/internal/integrations/channel"
	"github.com/multica-ai/multica/server/internal/integrations/channel/engine"
)

// botMessageData is the Gateway v1.2+ message event payload (data field).
type botMessageData struct {
	MessageID       string            `json:"message_id"`
	ChatID          string            `json:"chat_id"`
	ChatType        string            `json:"chat_type"`
	From            botSender         `json:"from"`
	Text            string            `json:"text"`
	Date            int64             `json:"date"`
	Message         *botTextMessage   `json:"message"`
	Timestamp       int64             `json:"timestamp"`
	Env             int               `json:"env"`
	EA              string            `json:"ea"`
	SessionID       string            `json:"session_id"`
	ParentSessionID *string           `json:"parent_session_id"`
	BotFullID       string            `json:"bot_full_id"`
	MessageType     string            `json:"message_type"`
	ReplyMessageID  *int64            `json:"reply_message_id"`
	Quoted          *botQuotedMessage `json:"quoted"`
	HistoryMessages []historyMsg      `json:"history_messages"`
}

type botSender struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type botTextMessage struct {
	Type    string        `json:"type"`
	Content string        `json:"content"`
	Images  []botImageRef `json:"images"`
}

type botImageRef struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	Size     int64  `json:"size"`
}

// botQuotedMessage is the optional Gateway v1.5+ data.quoted object (bot-api.md §6.3.1).
type botQuotedMessage struct {
	MessageID         string        `json:"message_id"`
	SenderID          string        `json:"sender_id"`
	FullSenderID      string        `json:"full_sender_id"`
	TimestampMS       *int64        `json:"timestamp_ms"`
	MessageType       string        `json:"message_type"`
	Text              string        `json:"text"`
	Images            []botImageRef `json:"images"`
	ImagesTotal       int           `json:"images_total"`
	ImagesUnavailable bool          `json:"images_unavailable"`
	Missing           bool          `json:"missing"`
}

type historyMsg struct {
	MessageID        string `json:"message_id"`
	MessageType      string `json:"message_type"`
	SenderID         string `json:"sender_id"`
	FullSenderID     string `json:"full_sender_id"`
	Content          string `json:"content"`
	MessageTimestamp int64  `json:"message_timestamp"`
}

// sharecrmQuotedImage pairs a quoted image download descriptor with the
// zero-based occurrence index of sharecrmQuotedImagePlaceholder in msg.Text.
type sharecrmQuotedImage struct {
	botImageRef
	InlineIndex int `json:"inline_index"`
}

// sharecrmRawEvent carries platform-only fields in InboundMessage.Raw.
type sharecrmRawEvent struct {
	AppID          string                `json:"app_id"`
	BotFullID      string                `json:"bot_full_id,omitempty"`
	SessionID      string                `json:"session_id,omitempty"`
	ReplyMessageID *int64                `json:"reply_message_id,omitempty"`
	History        []historyMsg          `json:"history_messages,omitempty"`
	EA             string                `json:"ea,omitempty"`
	Images         []botImageRef         `json:"images,omitempty"`
	ImageIndices   []int                 `json:"image_indices,omitempty"`
	QuotedImages   []sharecrmQuotedImage `json:"quoted_images,omitempty"`
}

// inboundFromEvent normalizes a Gateway message into channel.InboundMessage.
// appID is stamped by the receiving connection (routing key). ok=false for
// events that must not reach the engine (no sender / no chat).
//
// Group messages that reach the bot have already been @-filtered by the
// ShareCRM / 企信 side, so AddressedToBot is true for both direct and group.
func inboundFromEvent(data *botMessageData, appID, botFullID string) (channel.InboundMessage, bool) {
	if data == nil {
		return channel.InboundMessage{}, false
	}
	senderID := normalizeSenderID(data.From.ID, data.EA)
	if senderID == "" || strings.TrimSpace(data.ChatID) == "" {
		return channel.InboundMessage{}, false
	}

	chatType := channel.ChatTypeP2P
	if strings.EqualFold(strings.TrimSpace(data.ChatType), "group") {
		chatType = channel.ChatTypeGroup
	}

	caption := strings.TrimSpace(data.Text)
	if data.Message != nil && strings.TrimSpace(data.Message.Content) != "" {
		caption = strings.TrimSpace(data.Message.Content)
	}
	// Strip a leading @bot mention leftover in group text (OpenClaw parity)
	// before placeholders and quote enrichment, so CommandText stays the user's
	// own words and quoted commands never trigger control or /issue handling.
	if chatType == channel.ChatTypeGroup {
		caption = stripLeadingMention(caption, firstNonEmpty(data.BotFullID, botFullID))
	}

	images := collectInboundImages(data)
	quoteBlock, quotedImages := renderShareCRMQuotedMessage(data.Quoted)

	// Once Text is enriched with a quote block or image placeholders, the shared
	// Router can no longer strip a leading /new or /clear by comparing Text with
	// CommandText. Strip the directive from the visible instruction here while
	// preserving CommandText as the source of truth (except media-only /clear
	// without a quote, which preserves the existing placeholder CommandText).
	visibleCaption := caption
	commandText := caption
	forceFresh := false
	if quoteBlock != "" || len(images) > 0 {
		if control, ok := engine.ParseControlCommand(caption); ok {
			switch control.Kind {
			case engine.ControlCommandFreshSession:
				forceFresh = true
				visibleCaption = control.Body
				if control.Body == "" && quoteBlock == "" {
					// Media-bearing /clear without a quote is a real turn.
					// ForceFresh carries the already-consumed directive so
					// Router does not take the bare pending-fresh path.
					commandText = inboundImagePlaceholders(len(images))
				}
			case engine.ControlCommandNewChat:
				visibleCaption = control.Body
			}
		}
	}

	currentBody := joinNonEmpty("\n", visibleCaption, inboundImagePlaceholders(len(images)))
	text := joinNonEmpty("\n\n", quoteBlock, currentBody)

	// Compute each own image's zero-based occurrence index against the final
	// message text, so literal "[Image]" tokens inside quoted text or the
	// sender's caption cannot shift attachment binding onto the wrong marker.
	var imageIndices []int
	if len(images) > 0 {
		ownPrefix := joinNonEmpty("\n\n", quoteBlock, visibleCaption)
		baseIndex := strings.Count(ownPrefix, sharecrmImagePlaceholder)
		imageIndices = make([]int, len(images))
		for i := range images {
			imageIndices[i] = baseIndex + i
		}
	}

	msgID := strings.TrimSpace(data.MessageID)
	raw := sharecrmRawEvent{
		AppID:          appID,
		BotFullID:      firstNonEmpty(data.BotFullID, botFullID),
		SessionID:      data.SessionID,
		ReplyMessageID: data.ReplyMessageID,
		History:        data.HistoryMessages,
		EA:             data.EA,
		Images:         images,
		ImageIndices:   imageIndices,
		QuotedImages:   quotedImages,
	}
	rawJSON, _ := json.Marshal(raw)

	msgType := channel.MsgTypeText
	if visibleCaption == "" && quoteBlock == "" && len(images) > 0 {
		msgType = channel.MsgTypeImage
	} else if visibleCaption == "" && len(images) == 0 && len(quotedImages) > 0 && data.Quoted != nil && strings.TrimSpace(data.Quoted.Text) == "" {
		msgType = channel.MsgTypeImage
	}

	msg := channel.InboundMessage{
		EventID:            msgID,
		MessageID:          msgID,
		AddressedToBot:     true,
		Type:               msgType,
		Text:               text,
		CommandText:        commandText,
		HasSelectedContext: quoteBlock != "",
		ForceFresh:         forceFresh,
		Source: channel.Source{
			ChannelType: TypeShareCRM,
			ChatID:      data.ChatID,
			ChatType:    chatType,
			SenderID:    senderID,
		},
		Raw: rawJSON,
	}

	if data.ReplyMessageID != nil && *data.ReplyMessageID > 0 {
		msg.ReplyTo = &channel.ReplyCtx{MessageID: strconv.FormatInt(*data.ReplyMessageID, 10)}
	} else if data.Quoted != nil && strings.TrimSpace(data.Quoted.MessageID) != "" {
		msg.ReplyTo = &channel.ReplyCtx{MessageID: strings.TrimSpace(data.Quoted.MessageID)}
	}
	return msg, true
}

// renderShareCRMQuotedMessage renders Gateway v1.5 data.quoted as a standard
// Markdown blockquote and returns any downloadable quoted images with their
// occurrence indices inside the rendered block.
func renderShareCRMQuotedMessage(quoted *botQuotedMessage) (string, []sharecrmQuotedImage) {
	if !hasShareCRMQuotedContent(quoted) {
		return "", nil
	}
	if quoted.Missing {
		return channel.FormatQuotedMessage("", sharecrmQuotedUnavailablePlaceholder), nil
	}

	var body strings.Builder
	writeLine := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		if body.Len() > 0 {
			body.WriteByte('\n')
		}
		body.WriteString(s)
	}

	writeLine(quoted.Text)

	var media []sharecrmQuotedImage
	switch {
	case quoted.ImagesUnavailable:
		// Gateway explicitly reports images could not be fetched (e.g. external
		// interconnected chat or upstream error); never attempt downloads.
		writeLine(unavailableQuotedImagesLabel(quoted.ImagesTotal))
	case len(quoted.Images) > 0:
		shown := min(len(quoted.Images), maxShareCRMQuotedImages)
		for i := 0; i < shown; i++ {
			img := quoted.Images[i]
			idx := strings.Count(body.String(), sharecrmQuotedImagePlaceholder)
			writeLine(sharecrmQuotedImagePlaceholder)
			rawURL := strings.TrimSpace(img.URL)
			if rawURL == "" {
				// Leave the unavailable placeholder without queuing a download;
				// subsequent images still count past this occurrence.
				continue
			}
			name := strings.TrimSpace(img.Filename)
			if name == "" {
				name = "image"
			}
			media = append(media, sharecrmQuotedImage{
				botImageRef: botImageRef{
					URL:      rawURL,
					Filename: name,
					Width:    img.Width,
					Height:   img.Height,
					Size:     img.Size,
				},
				InlineIndex: idx,
			})
		}
		if quoted.ImagesTotal > shown {
			omitted := quoted.ImagesTotal - shown
			if omitted == 1 {
				writeLine("[1 more image omitted]")
			} else {
				writeLine(fmt.Sprintf("[%d more images omitted]", omitted))
			}
		}
	case quoted.ImagesTotal > 0:
		writeLine(unavailableQuotedImagesLabel(quoted.ImagesTotal))
	}

	renderedBody := strings.TrimSpace(body.String())
	if renderedBody == "" {
		renderedBody = sharecrmQuotedUnavailablePlaceholder
	}
	// Gateway quoted payloads carry only opaque sender IDs (sender_id /
	// full_sender_id), not human display names. Omit the author heading just
	// like DingTalk does when only a platform ID is available.
	return channel.FormatQuotedMessage("", renderedBody), media
}

func hasShareCRMQuotedContent(q *botQuotedMessage) bool {
	if q == nil {
		return false
	}
	return strings.TrimSpace(q.MessageID) != "" ||
		strings.TrimSpace(q.SenderID) != "" ||
		strings.TrimSpace(q.FullSenderID) != "" ||
		strings.TrimSpace(q.MessageType) != "" ||
		strings.TrimSpace(q.Text) != "" ||
		len(q.Images) > 0 ||
		q.ImagesTotal > 0 ||
		q.ImagesUnavailable ||
		q.Missing
}

func unavailableQuotedImagesLabel(total int) string {
	if total > 1 {
		return fmt.Sprintf("[Images unavailable: %d]", total)
	}
	return sharecrmQuotedImagePlaceholder
}

// normalizeSenderID prefers the full E.{ea}.{id} form used as the binding key.
func normalizeSenderID(rawID, ea string) string {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return ""
	}
	if strings.HasPrefix(id, "E.") {
		return id
	}
	ea = strings.TrimSpace(ea)
	if ea != "" {
		return "E." + ea + "." + id
	}
	return id
}

func stripLeadingMention(text, botFullID string) string {
	normalized := strings.TrimSpace(text)
	if normalized == "" || botFullID == "" {
		return normalized
	}
	candidates := []string{botFullID}
	if i := strings.LastIndex(botFullID, "."); i >= 0 && i+1 < len(botFullID) {
		candidates = append(candidates, botFullID[i+1:])
	}
	lower := strings.ToLower(normalized)
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		// Match @candidate or candidate at the start, optional separators.
		for _, prefix := range []string{"@" + c, c} {
			pl := strings.ToLower(prefix)
			if !strings.HasPrefix(lower, pl) {
				continue
			}
			rest := strings.TrimSpace(normalized[len(prefix):])
			rest = strings.TrimLeft(rest, ",:：， \t-")
			return strings.TrimSpace(rest)
		}
	}
	return normalized
}

func collectInboundImages(data *botMessageData) []botImageRef {
	if data == nil || data.Message == nil {
		return nil
	}
	var out []botImageRef
	for _, image := range data.Message.Images {
		url := strings.TrimSpace(image.URL)
		if url == "" {
			continue
		}
		name := strings.TrimSpace(image.Filename)
		if name == "" {
			name = "image"
		}
		out = append(out, botImageRef{
			URL:      url,
			Filename: name,
			Width:    image.Width,
			Height:   image.Height,
			Size:     image.Size,
		})
	}
	return out
}

const (
	// sharecrmImagePlaceholder is the durable body marker the engine replaces
	// with a stored attachment link. Same token DingTalk uses, so mixed
	// caption+image messages keep a stable inline position even if one fetch fails.
	sharecrmImagePlaceholder = "[Image]"

	// sharecrmQuotedImagePlaceholder marks a quoted image inside the blockquote.
	// Using a distinct marker with InlineIDOnly lets the engine rewrite it to
	// "[Image: <attachment-uuid>]" on success without colliding with the
	// sender's own "[Image]" markers or presenting quoted media as sender-attached.
	sharecrmQuotedImagePlaceholder = "[Image: unavailable]"

	// sharecrmQuotedUnavailablePlaceholder matches the cross-channel placeholder
	// when a quoted message is missing or carries no readable content.
	sharecrmQuotedUnavailablePlaceholder = "[quoted content unavailable]"

	// maxShareCRMQuotedImages matches Gateway v1.5's 4-image cap for quoted messages.
	maxShareCRMQuotedImages = 4
)

func inboundImagePlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	parts := make([]string, n)
	for i := range parts {
		parts[i] = sharecrmImagePlaceholder
	}
	return strings.Join(parts, "\n")
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, sep)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
