package diary

import (
	"testing"
	"time"
)

func TestPlaytimeOf(t *testing.T) {
	played := func(day, hours int) PlayedTime {
		return PlayedTime{OccurredOn: time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC), Duration: time.Duration(hours) * time.Hour}
	}
	for name, tt := range map[string]struct {
		sessions, totals []PlayedTime
		want             Playtime
	}{
		"nothing":               {nil, nil, Playtime{}},
		"only sessions":         {[]PlayedTime{played(1, 2), played(3, 4)}, nil, Playtime{Duration: 6 * time.Hour, Partial: true}},
		"only a total":          {nil, []PlayedTime{played(1, 30)}, Playtime{Duration: 30 * time.Hour}},
		"sessions around it":    {[]PlayedTime{played(1, 1), played(2, 2), played(3, 4), played(4, 8)}, []PlayedTime{played(2, 30)}, Playtime{Duration: 42 * time.Hour}},
		"told in another order": {[]PlayedTime{played(4, 8), played(1, 1)}, []PlayedTime{played(5, 50), played(2, 30)}, Playtime{Duration: 50 * time.Hour}},
		"lower, later total":    {[]PlayedTime{played(2, 1)}, []PlayedTime{played(1, 30), played(3, 20)}, Playtime{Duration: 20 * time.Hour}},
		"totals of the same day, the last one told counts": {nil, []PlayedTime{played(1, 30), played(1, 25)}, Playtime{Duration: 25 * time.Hour}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := playtimeOf(tt.sessions, tt.totals); got != tt.want {
				t.Errorf("playtimeOf = %+v, want %+v", got, tt.want)
			}
		})
	}
}
