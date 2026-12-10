package activities

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestToScanBody(t *testing.T) {
	t.Parallel()
	scanID := uuid.MustParse("01940000-0000-7000-8000-000000000001")
	actID := uuid.MustParse("01940000-0000-7000-8000-000000000002")
	nick := "Ton"
	sid := "6530000021"
	at := time.Date(2027, 1, 28, 19, 2, 11, 0, time.FixedZone("ICT", 7*3600))

	cases := []struct {
		name string
		in   Result
		want string
	}{
		{
			name: "fresh scan",
			in: Result{
				ScanID:        scanID,
				User:          Person{ID: uuid.New(), Nickname: &nick, FirstName: "Thiti", LastName: "S", StudentID: &sid},
				Activity:      ActivityRef{ID: actID, Name: "Photo booth"},
				PointsAwarded: 3,
				ScannedAt:     at,
			},
			want: `{"scanId":"01940000-0000-7000-8000-000000000001","replayed":false,` +
				`"user":{"nickname":"Ton","firstName":"Thiti","lastName":"S","studentId":"6530000021"},` +
				`"activity":{"id":"01940000-0000-7000-8000-000000000002","name":"Photo booth"},` +
				`"pointsAwarded":3,"scannedAt":"2027-01-28T19:02:11+07:00"}`,
		},
		{
			name: "replayed scan of a person with no nickname or student id",
			in: Result{
				ScanID:        scanID,
				Replayed:      true,
				User:          Person{ID: uuid.New(), FirstName: "Guest", LastName: "G"},
				Activity:      ActivityRef{ID: actID, Name: "Quiz"},
				PointsAwarded: 1,
				ScannedAt:     at,
			},
			want: `{"scanId":"01940000-0000-7000-8000-000000000001","replayed":true,` +
				`"user":{"nickname":null,"firstName":"Guest","lastName":"G","studentId":null},` +
				`"activity":{"id":"01940000-0000-7000-8000-000000000002","name":"Quiz"},` +
				`"pointsAwarded":1,"scannedAt":"2027-01-28T19:02:11+07:00"}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(toScanBody(c.in))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != c.want {
				t.Errorf("body = %s\nwant   %s", got, c.want)
			}
		})
	}
}
