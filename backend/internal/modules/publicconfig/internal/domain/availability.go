package domain

type Availability struct {
	Reports, Media bool
	Mode           string
	MessageKey     *string
}

func Status(reports, media, hasCoverage bool) Availability {
	if reports && hasCoverage {
		return Availability{Reports: true, Media: media, Mode: "normal"}
	}
	key := "service.read_only"
	return Availability{Mode: "read_only", MessageKey: &key}
}
