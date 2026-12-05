package cse

import (
	"errors"
	"testing"
)

func TestDecodeAnnouncementPayload(t *testing.T) {
	m, raw, err := DecodeAnnouncementPayload([]byte(`{"reqBaseAnnouncement":{"id":40330,"dType":"ExtraOrdinaryGeneralMeetingInitial","dateOfEgm":"2026-12-29"}}`))
	if err != nil || m["dType"] != "ExtraOrdinaryGeneralMeetingInitial" || len(raw) == 0 {
		t.Fatalf("decode = %v %s %v", m, raw, err)
	}
	for _, body := range []string{"", "  ", `{"reqBaseAnnouncement":null}`, `{}`} {
		if _, _, err := DecodeAnnouncementPayload([]byte(body)); !errors.Is(err, ErrEmptyAnnouncement) {
			t.Errorf("body %q: err = %v, want ErrEmptyAnnouncement", body, err)
		}
	}
	if _, _, err := DecodeAnnouncementPayload([]byte(`<html>`)); err == nil || errors.Is(err, ErrEmptyAnnouncement) {
		t.Errorf("html body: err = %v", err)
	}
}
