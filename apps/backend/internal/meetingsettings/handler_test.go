package meetingsettings

import "testing"

func TestMeetingSettingsValidation(t *testing.T) {
	enabled := true
	amount := int64(2500)
	valid := settingsInput{Enabled: &enabled, Currency: "USD", OnlineAmountMinor: &amount}
	if message := validateSettings(valid); message != "" {
		t.Fatalf("valid settings rejected: %s", message)
	}
	negative := int64(-1)
	valid.OnlineAmountMinor = &negative
	if message := validateSettings(valid); message == "" {
		t.Fatal("negative amount was accepted")
	}
	valid.OnlineAmountMinor = &amount
	valid.GroupMeeting = true
	if message := validateSettings(valid); message == "" {
		t.Fatal("incomplete group configuration was accepted")
	}
}

func TestMeetingSlotValidation(t *testing.T) {
	if !validDay("monday") || validDay("holiday") {
		t.Fatal("day validation is incorrect")
	}
	if !validMeetingType("online") || !validMeetingType("all") || validMeetingType("remote") {
		t.Fatal("meeting type validation is incorrect")
	}
	if !validTimeRange("09:00", "10:30") || validTimeRange("10:30", "09:00") || validTimeRange("9am", "10:00") {
		t.Fatal("time range validation is incorrect")
	}
}
