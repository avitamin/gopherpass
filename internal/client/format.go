package client

import (
	"fmt"
	"strings"
	"time"

	"github.com/avitamin/gopherspass/internal/domain"
)

type loginPasswordPayload struct {
	Title    string `json:"title"`
	Login    string `json:"login"`
	Password string `json:"password"`
	Meta     string `json:"meta,omitempty"`
}

type textPayload struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Meta    string `json:"meta,omitempty"`
}

type binaryPayload struct {
	Title    string `json:"title"`
	Filename string `json:"filename"`
	Data     string `json:"data"`
	Meta     string `json:"meta,omitempty"`
}

type cardPayload struct {
	Title  string `json:"title"`
	Number string `json:"number"`
	Holder string `json:"holder"`
	Expiry string `json:"expiry"`
	CVV    string `json:"cvv"`
	Meta   string `json:"meta,omitempty"`
}

type itemView struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Title     string    `json:"title,omitempty"`
	Login     string    `json:"login,omitempty"`
	Password  string    `json:"password,omitempty"`
	Meta      string    `json:"meta,omitempty"`
	Content   string    `json:"content,omitempty"`
	Filename  string    `json:"filename,omitempty"`
	Data      string    `json:"data,omitempty"`
	Number    string    `json:"number,omitempty"`
	Holder    string    `json:"holder,omitempty"`
	Expiry    string    `json:"expiry,omitempty"`
	CVV       string    `json:"cvv,omitempty"`
}

type itemCommandOutput struct {
	Status    string     `json:"status"`
	ID        string     `json:"id,omitempty"`
	Type      string     `json:"type,omitempty"`
	Version   int64      `json:"version,omitempty"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

func formatListItemsText(items []domain.ItemSummary) string {
	var builder strings.Builder
	builder.WriteString("ID        TYPE            VERSION   UPDATED_AT\n")
	for _, item := range items {
		fmt.Fprintf(&builder, "%-9s %-15s %-8d %s\n", item.ID, item.Type, item.Version, item.UpdatedAt.UTC().Format(time.RFC3339))
	}

	return builder.String()
}

func formatItemText(item itemView) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "type: %s\n", item.Type)

	switch item.Type {
	case domain.ItemTypeLoginPassword:
		fmt.Fprintf(&builder, "title: %s\n", item.Title)
		fmt.Fprintf(&builder, "login: %s\n", item.Login)
		fmt.Fprintf(&builder, "password: %s\n", item.Password)
		if item.Meta != "" {
			fmt.Fprintf(&builder, "meta: %s\n", item.Meta)
		}
	case domain.ItemTypeText:
		fmt.Fprintf(&builder, "title: %s\n", item.Title)
		fmt.Fprintf(&builder, "content: %s\n", item.Content)
		if item.Meta != "" {
			fmt.Fprintf(&builder, "meta: %s\n", item.Meta)
		}
	case domain.ItemTypeBinary:
		fmt.Fprintf(&builder, "title: %s\n", item.Title)
		fmt.Fprintf(&builder, "filename: %s\n", item.Filename)
		fmt.Fprintf(&builder, "data: %s\n", item.Data)
		if item.Meta != "" {
			fmt.Fprintf(&builder, "meta: %s\n", item.Meta)
		}
	case domain.ItemTypeCard:
		fmt.Fprintf(&builder, "title: %s\n", item.Title)
		fmt.Fprintf(&builder, "number: %s\n", item.Number)
		fmt.Fprintf(&builder, "holder: %s\n", item.Holder)
		fmt.Fprintf(&builder, "expiry: %s\n", item.Expiry)
		fmt.Fprintf(&builder, "cvv: %s\n", item.CVV)
		if item.Meta != "" {
			fmt.Fprintf(&builder, "meta: %s\n", item.Meta)
		}
	}

	fmt.Fprintf(&builder, "version: %d\n", item.Version)
	fmt.Fprintf(&builder, "updated_at: %s\n", item.UpdatedAt.UTC().Format(time.RFC3339))
	return builder.String()
}

func formatCreatedItemText(id string, version int64) string {
	return fmt.Sprintf("item created\nid: %s\nversion: %d\n", id, version)
}

func formatUpdatedItemText(id string, version int64) string {
	return fmt.Sprintf("item updated\nid: %s\nversion: %d\n", id, version)
}

func formatDeletedItemText() string {
	return "item deleted\n"
}

func newCreatedItemOutput(response *domain.CreateItemResponse) itemCommandOutput {
	output := itemCommandOutput{
		Status:  "item created",
		ID:      response.ID,
		Version: response.Version,
	}
	output.CreatedAt = &response.CreatedAt
	output.UpdatedAt = &response.UpdatedAt
	return output
}

func newUpdatedItemOutput(response *domain.UpdateItemResponse) itemCommandOutput {
	output := itemCommandOutput{
		Status:  "item updated",
		ID:      response.ID,
		Version: response.Version,
	}
	output.UpdatedAt = &response.UpdatedAt
	return output
}

func newDeletedItemOutput(id string) itemCommandOutput {
	return itemCommandOutput{
		Status: "item deleted",
		ID:     id,
	}
}
