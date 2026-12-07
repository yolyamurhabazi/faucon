package authorization

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIHasCompleteAuthorizationMatrix(t *testing.T) {
	contract, err := os.Open(filepath.Join("..", "..", "api", "openapi.v3.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer contract.Close()
	policies, err := FromOpenAPI(contract)
	if err != nil {
		t.Fatal(err)
	}
	if len(policies) != 512 {
		t.Fatalf("expected all 512 API operations, got %d", len(policies))
	}
	seen := make(map[string]bool, len(policies))
	credentialPublic := false
	avatarPublic := false
	publicRegions := 0
	publicMeetingPackages := false
	protectedMeetingPackageAcquisition := false
	publicMeetingAvailability := false
	protectedMeetingReservation := false
	protectedLegacyLearningResolution := false
	for _, policy := range policies {
		key := policy.Method + " " + policy.Path
		if seen[key] {
			t.Fatalf("duplicate authorization policy %s", key)
		}
		seen[key] = true
		if key == "GET /api/v3/credentials/{publicId}" && policy.Access == AccessPublic && !policy.Session {
			credentialPublic = true
		}
		if key == "GET /api/v3/avatars/{identifier}" && policy.Access == AccessPublic && !policy.Session {
			avatarPublic = true
		}
		if len(policy.Path) >= len("/api/v3/regions/") && policy.Path[:len("/api/v3/regions/")] == "/api/v3/regions/" && policy.Access == AccessPublic && !policy.Session {
			publicRegions++
		}
		if key == "GET /api/v3/meeting-packages" && policy.Access == AccessPublic && !policy.Session {
			publicMeetingPackages = true
		}
		if key == "POST /api/v3/meeting-packages/{identifier}/acquire" && policy.Session && policy.Verified && policy.CSRF && policy.ResourceGuard == "meeting_package_acquisition_eligibility" {
			protectedMeetingPackageAcquisition = true
		}
		if key == "GET /api/v3/instructors/{username}/meetings" && policy.Access == AccessPublic && !policy.Session {
			publicMeetingAvailability = true
		}
		if key == "POST /api/v3/instructors/{username}/meeting-bookings" && policy.Session && policy.Verified && policy.CSRF && policy.ResourceGuard == "meeting_booking_reservation_eligibility" {
			protectedMeetingReservation = true
		}
		if key == "GET /api/v3/learning/{identifier}/legacy-items/{legacy}" && policy.Session && policy.Verified && !policy.CSRF && policy.ResourceGuard == "course_enrollment_or_author" {
			protectedLegacyLearningResolution = true
		}
		if policy.Session && policy.Verified && policy.Access != AccessAdministrator && policy.ResourceGuard == "" && policy.Permission == "" {
			t.Fatalf("protected business route has neither permission nor resource guard: %s", key)
		}
	}
	if !credentialPublic {
		t.Fatal("public credential verification policy is missing")
	}
	if !avatarPublic {
		t.Fatal("public avatar policy is missing")
	}
	if publicRegions != 4 {
		t.Fatalf("expected 4 public region policies, got %d", publicRegions)
	}
	if !publicMeetingPackages {
		t.Fatal("public meeting package catalogue policy is missing")
	}
	if !protectedMeetingPackageAcquisition {
		t.Fatal("verified meeting package acquisition policy is missing")
	}
	if !publicMeetingAvailability {
		t.Fatal("public meeting availability policy is missing")
	}
	if !protectedMeetingReservation {
		t.Fatal("verified public meeting reservation policy is missing")
	}
	if !protectedLegacyLearningResolution {
		t.Fatal("verified legacy learning resolution policy is missing")
	}
}
