package evaluator

import (
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"strings"
	"sync"
	"time"
)

// DateTimeData holds Go's time.Time for DateTime/DateTimeImmutable instances
type DateTimeData struct {
	Time time.Time
}

// DateTimeZoneData holds Go's time.Location for DateTimeZone instances
type DateTimeZoneData struct {
	Location *time.Location
}

// parseDateTimeZone parses a PHP timezone string into a *time.Location
func parseDateTimeZone(tz string) (*time.Location, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return time.UTC, nil
	}

	// (cleaned comment)
	if tz[0] == '+' || tz[0] == '-' {
		// Parse as fixed offset
		t, err := time.Parse("-07:00", tz)
		if err != nil {
			// Try without colon: +0800
			t, err = time.Parse("-0700", tz)
			if err != nil {
				return nil, err
			}
		}
		_, offset := t.Zone()
		return time.FixedZone(tz, offset), nil
	}

	// Try standard timezone name
	loc, err := time.LoadLocation(tz)
	if err != nil {
		// Common aliases
		switch strings.ToUpper(tz) {
		case "UTC", "GMT":
			return time.UTC, nil
		default:
			return nil, err
		}
	}
	return loc, nil
}

// parseDateTimeString parses a PHP datetime string into a time.Time
func parseDateTimeString(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	if loc == nil {
		loc = time.UTC
	}

	// "now" or empty
	if s == "" || strings.ToLower(s) == "now" {
		return time.Now().In(loc), nil
	}

	// Unix timestamp format: "@1234567890"
	if s[0] == '@' {
		ts := strings.TrimSpace(s[1:])
		t, err := parseRelativeTime(ts, time.Now())
		if err != nil {
			// Try as plain integer
			var timestamp int64
			for _, c := range ts {
				if c >= '0' && c <= '9' {
					timestamp = timestamp*10 + int64(c-'0')
				} else if c == '-' && timestamp == 0 {
					// negative timestamp, handle below
				} else {
					break
				}
			}
			if ts[0] == '-' {
				timestamp = -timestamp
			}
			return time.Unix(timestamp, 0).In(time.UTC), nil
		}
		return t.In(time.UTC), nil
	}

	// Try common PHP date formats
	formats := []string{
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999",
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999-07:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02 15:04:05Z07:00",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02",
		"01/02/2006",
		"Jan 2, 2006",
		"January 2, 2006",
		"Mon, 02 Jan 2006 15:04:05 -0700",
		time.RFC1123Z,
		time.RFC1123,
		time.RFC3339,
		time.RFC822,
		time.RFC822Z,
	}

	for _, format := range formats {
		t, err := time.Parse(format, s)
		if err == nil {
			// If no timezone in format, use provided location
			if t.Location() == time.UTC && !strings.ContainsAny(format, "Z-+") {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
			}
			return t, nil
		}
	}

	// Fall back to parseRelativeTime (handles "yesterday", "+1 day", etc.)
	t, err := parseRelativeTime(s, time.Now().In(loc))
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

// NewDateTimeZoneClass creates the DateTimeZone PHP class
func NewDateTimeZoneClass() *object.Class {
	c := &object.Class{
		Name:             "DateTimeZone",
		Methods:          make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	c.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		tz := "UTC"
		if len(params.Args) >= 1 {
			tz = params.Args[0].ToPHPString()
		}
		loc, err := parseDateTimeZone(tz)
		if err != nil {
			// (cleaned comment)
			loc = time.UTC
		}
		params.Instance.InternalData = &DateTimeZoneData{Location: loc}
		params.Instance.Properties["timezone"] = &object.String{Value: tz}
		return object.NULL
	}, nil)

	c.Methods["getname"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		data, ok := params.Instance.InternalData.(*DateTimeZoneData)
		if !ok {
			return &object.String{Value: "UTC"}
		}
		return &object.String{Value: data.Location.String()}
	}, nil)

	c.Methods["getoffset"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
		data, ok := params.Instance.InternalData.(*DateTimeZoneData)
		if !ok {
			return &object.Integer{Value: 0}
		}
		// getOffset needs a DateTime object as argument
		_, offset := time.Now().In(data.Location).Zone()
		return &object.Integer{Value: int64(offset)}
	}, nil)

	return c
}

// NewDateTimeClass creates the DateTime PHP class
func NewDateTimeClass() *object.Class {
	c := &object.Class{
		Name:             "DateTime",
		Methods:          make(map[string]*object.Function),
		StaticMethods:    make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	c.Methods["__construct"] = object.NewBuiltinMethod(dateTimeConstruct, nil)
	c.Methods["format"] = object.NewBuiltinMethod(dateTimeFormat, nil)
	c.Methods["gettimestamp"] = object.NewBuiltinMethod(dateTimeGetTimestamp, nil)
	c.Methods["getoffset"] = object.NewBuiltinMethod(dateTimeGetOffset, nil)
	c.Methods["settimezone"] = object.NewBuiltinMethod(dateTimeSetTimezone, nil)
	c.Methods["modify"] = object.NewBuiltinMethod(dateTimeModify, nil)
	c.Methods["setdate"] = object.NewBuiltinMethod(dateTimeSetDate, nil)
	c.Methods["settime"] = object.NewBuiltinMethod(dateTimeSetTime, nil)
	c.Methods["diff"] = object.NewBuiltinMethod(dateTimeDiff, nil)
	c.Methods["gettimezone"] = object.NewBuiltinMethod(dateTimeGetTimezone, nil)
	c.Methods["settimestamp"] = object.NewBuiltinMethod(dateTimeSetTimestamp, nil)
	c.Methods["setisodate"] = object.NewBuiltinMethod(dateTimeSetISODate, nil)
	c.Methods["setdatetime"] = object.NewBuiltinMethod(dateTimeSetDateTime, nil)
	c.Methods["setmicroseconds"] = object.NewBuiltinMethod(dateTimeSetMicroseconds, nil)
	c.Methods["getmicroseconds"] = object.NewBuiltinMethod(dateTimeGetMicroseconds, nil)

	// DateTime constants
	c.Constants = map[string]object.Object{
		"ATOM":    &object.String{Value: "Y-m-d\\TH:i:sP"},
		"COOKIE":  &object.String{Value: "l, d-M-Y H:i:s T"},
		"ISO8601": &object.String{Value: "Y-m-d\\TH:i:sO"},
		"RFC822":  &object.String{Value: "D, d M y H:i:s O"},
		"RFC850":  &object.String{Value: "l, d-M-y H:i:s T"},
		"RFC1036": &object.String{Value: "D, d M y H:i:s O"},
		"RFC1123": &object.String{Value: "D, d M Y H:i:s O"},
		"RFC7231": &object.String{Value: "D, d M Y H:i:s \\G\\M\\T"},
		"RFC2822": &object.String{Value: "D, d M Y H:i:s O"},
		"RFC3339": &object.String{Value: "Y-m-d\\TH:i:sP"},
		"RSS":     &object.String{Value: "D, d M Y H:i:s O"},
		"W3C":     &object.String{Value: "Y-m-d\\TH:i:sP"},
	}

	return c
}

// NewDateTimeImmutableClass creates the DateTimeImmutable PHP class (same methods, immutable semantics)
func NewDateTimeImmutableClass() *object.Class {
	c := &object.Class{
		Name:             "DateTimeImmutable",
		Methods:          make(map[string]*object.Function),
		StaticMethods:    make(map[string]*object.Function),
		MethodVisibility: make(map[string]int),
		Properties:       make(map[string]object.Object),
		PropVisibility:   make(map[string]int),
	}

	// DateTimeImmutable has the same methods as DateTime
	c.Methods["__construct"] = object.NewBuiltinMethod(dateTimeConstruct, nil)
	c.Methods["format"] = object.NewBuiltinMethod(dateTimeFormat, nil)
	c.Methods["gettimestamp"] = object.NewBuiltinMethod(dateTimeGetTimestamp, nil)
	c.Methods["getoffset"] = object.NewBuiltinMethod(dateTimeGetOffset, nil)
	c.Methods["settimezone"] = object.NewBuiltinMethod(dateTimeSetTimezone, nil)
	c.Methods["modify"] = object.NewBuiltinMethod(dateTimeModify, nil)
	c.Methods["setdate"] = object.NewBuiltinMethod(dateTimeSetDate, nil)
	c.Methods["settime"] = object.NewBuiltinMethod(dateTimeSetTime, nil)
	c.Methods["diff"] = object.NewBuiltinMethod(dateTimeDiff, nil)
	c.Methods["gettimezone"] = object.NewBuiltinMethod(dateTimeGetTimezone, nil)
	c.Methods["settimestamp"] = object.NewBuiltinMethod(dateTimeSetTimestamp, nil)
	c.Methods["setisodate"] = object.NewBuiltinMethod(dateTimeSetISODate, nil)
	c.Methods["setdatetime"] = object.NewBuiltinMethod(dateTimeSetDateTime, nil)
	c.Methods["setmicroseconds"] = object.NewBuiltinMethod(dateTimeSetMicroseconds, nil)
	c.Methods["getmicroseconds"] = object.NewBuiltinMethod(dateTimeGetMicroseconds, nil)

	c.Constants = map[string]object.Object{
		"ATOM":    &object.String{Value: "Y-m-d\\TH:i:sP"},
		"COOKIE":  &object.String{Value: "l, d-M-Y H:i:s T"},
		"ISO8601": &object.String{Value: "Y-m-d\\TH:i:sO"},
		"RFC822":  &object.String{Value: "D, d M y H:i:s O"},
		"RFC850":  &object.String{Value: "l, d-M-y H:i:s T"},
		"RFC1036": &object.String{Value: "D, d M y H:i:s O"},
		"RFC1123": &object.String{Value: "D, d M Y H:i:s O"},
		"RFC7231": &object.String{Value: "D, d M Y H:i:s \\G\\M\\T"},
		"RFC2822": &object.String{Value: "D, d M Y H:i:s O"},
		"RFC3339": &object.String{Value: "Y-m-d\\TH:i:sP"},
		"RSS":     &object.String{Value: "D, d M Y H:i:s O"},
		"W3C":     &object.String{Value: "Y-m-d\\TH:i:sP"},
	}

	return c
}

// --- Shared method implementations ---

func dateTimeConstruct(params object.BuiltinParams) object.Object {
	dateStr := "now"
	var loc *time.Location

	if len(params.Args) >= 1 && params.Args[0] != object.NULL {
		dateStr = params.Args[0].ToPHPString()
	}

	// Second arg: DateTimeZone
	if len(params.Args) >= 2 && params.Args[1] != object.NULL {
		if tzInst, ok := params.Args[1].(*object.Instance); ok {
			if tzData, ok := tzInst.InternalData.(*DateTimeZoneData); ok {
				loc = tzData.Location
			}
		}
	}

	if loc == nil {
		loc = time.Local
	}

	t, err := parseDateTimeString(dateStr, loc)
	if err != nil {
		return object.FALSE
	}

	params.Instance.InternalData = &DateTimeData{Time: t}
	return object.NULL
}

func dateTimeFormat(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 1 {
		return object.FALSE
	}
	format := params.Args[0].ToPHPString()
	return &object.String{Value: formatPHPDate(format, data.Time)}
}

func dateTimeGetTimestamp(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	return &object.Integer{Value: data.Time.Unix()}
}

func dateTimeGetOffset(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return &object.Integer{Value: 0}
	}
	_, offset := data.Time.Zone()
	return &object.Integer{Value: int64(offset)}
}

func dateTimeSetTimezone(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 1 {
		return object.FALSE
	}

	var loc *time.Location
	if tzInst, ok := params.Args[0].(*object.Instance); ok {
		if tzData, ok := tzInst.InternalData.(*DateTimeZoneData); ok {
			loc = tzData.Location
		}
	}
	if loc == nil {
		return object.FALSE
	}

	data.Time = data.Time.In(loc)
	return params.Instance // return $this for chaining
}

func dateTimeModify(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 1 {
		return object.FALSE
	}

	modifier := params.Args[0].ToPHPString()
	t, err := parseRelativeTime(modifier, data.Time)
	if err != nil {
		return object.FALSE
	}
	data.Time = t
	return params.Instance
}

func dateTimeSetDate(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 3 {
		return object.FALSE
	}
	year := int(toInt64(params.Args[0]))
	month := time.Month(toInt64(params.Args[1]))
	day := int(toInt64(params.Args[2]))
	data.Time = time.Date(year, month, day, data.Time.Hour(), data.Time.Minute(), data.Time.Second(), data.Time.Nanosecond(), data.Time.Location())
	return params.Instance
}

func dateTimeSetTime(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 2 {
		return object.FALSE
	}
	hour := int(toInt64(params.Args[0]))
	minute := int(toInt64(params.Args[1]))
	second := 0
	if len(params.Args) >= 3 {
		second = int(toInt64(params.Args[2]))
	}
	data.Time = time.Date(data.Time.Year(), data.Time.Month(), data.Time.Day(), hour, minute, second, 0, data.Time.Location())
	return params.Instance
}

func dateTimeDiff(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 1 {
		return object.FALSE
	}
	otherInst, ok := params.Args[0].(*object.Instance)
	if !ok {
		return object.FALSE
	}
	otherData, ok := otherInst.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}

	diff := otherData.Time.Sub(data.Time)
	days := int64(diff.Hours() / 24)

	// Return a simple stdClass-like DateInterval object
	props := map[string]object.Object{
		"y":      &object.Integer{Value: 0},
		"m":      &object.Integer{Value: 0},
		"d":      &object.Integer{Value: days},
		"h":      &object.Integer{Value: int64(diff.Hours()) % 24},
		"i":      &object.Integer{Value: int64(diff.Minutes()) % 60},
		"s":      &object.Integer{Value: int64(diff.Seconds()) % 60},
		"days":   &object.Integer{Value: days},
		"invert": &object.Integer{Value: 0},
	}
	if days < 0 {
		props["invert"] = &object.Integer{Value: 1}
		props["days"] = &object.Integer{Value: -days}
	}

	return &object.Instance{
		Class:      sharedDateIntervalClass,
		Properties: props,
	}
}

func dateTimeGetTimezone(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}

	loc := data.Time.Location()
	tzInstance := &object.Instance{
		Class:        sharedDTZClass,
		Properties:   make(map[string]object.Object),
		InternalData: &DateTimeZoneData{Location: loc},
	}
	tzInstance.Properties["timezone"] = &object.String{Value: loc.String()}
	return tzInstance
}

func dateTimeSetTimestamp(params object.BuiltinParams) object.Object {
	if len(params.Args) < 1 {
		return object.FALSE
	}
	timestamp := toInt64(params.Args[0])
	t := time.Unix(timestamp, 0)
	// Preserve timezone from existing data if available
	if data, ok := params.Instance.InternalData.(*DateTimeData); ok {
		t = t.In(data.Time.Location())
	}
	params.Instance.InternalData = &DateTimeData{Time: t}
	return params.Instance
}

func dateTimeSetISODate(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 2 {
		return object.FALSE
	}
	year := int(toInt64(params.Args[0]))
	week := int(toInt64(params.Args[1]))
	dayOfWeek := 1 // Monday by default
	if len(params.Args) >= 3 {
		dayOfWeek = int(toInt64(params.Args[2]))
	}
	// ISO 8601: week 1 contains Jan 4. Calculate the date.
	// Find Jan 4 of the given year, then find the Monday of that week.
	jan4 := time.Date(year, time.January, 4, 0, 0, 0, 0, data.Time.Location())
	// ISO weekday: Monday=1..Sunday=7
	isoDay := int(jan4.Weekday())
	if isoDay == 0 {
		isoDay = 7
	}
	// Monday of week 1
	mondayW1 := jan4.AddDate(0, 0, -(isoDay - 1))
	// Target date
	target := mondayW1.AddDate(0, 0, (week-1)*7+(dayOfWeek-1))
	data.Time = time.Date(target.Year(), target.Month(), target.Day(),
		data.Time.Hour(), data.Time.Minute(), data.Time.Second(),
		data.Time.Nanosecond(), data.Time.Location())
	return params.Instance
}

func dateTimeSetDateTime(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	if len(params.Args) < 6 {
		return object.FALSE
	}
	year := int(toInt64(params.Args[0]))
	month := time.Month(toInt64(params.Args[1]))
	day := int(toInt64(params.Args[2]))
	hour := int(toInt64(params.Args[3]))
	minute := int(toInt64(params.Args[4]))
	second := int(toInt64(params.Args[5]))
	micro := 0
	if len(params.Args) >= 7 {
		micro = int(toInt64(params.Args[6]))
	}
	data.Time = time.Date(year, month, day, hour, minute, second, micro*1000, data.Time.Location())
	return params.Instance
}

func dateTimeSetMicroseconds(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return object.FALSE
	}
	micro := int64(0)
	if len(params.Args) >= 1 {
		micro = toInt64(params.Args[0])
	}
	t := data.Time
	data.Time = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(),
		int(micro)*1000, t.Location())
	return params.Instance
}

func dateTimeGetMicroseconds(params object.BuiltinParams) object.Object {
	data, ok := params.Instance.InternalData.(*DateTimeData)
	if !ok {
		return &object.Integer{Value: 0}
	}
	micro := int64(data.Time.Nanosecond() / 1000)
	return &object.Integer{Value: micro}
}

var (
	dateTimeClassesOnce     sync.Once
	sharedDTClass           *object.Class
	sharedDTZClass          *object.Class
	sharedDTIClass          *object.Class
	sharedDateIntervalClass *object.Class
)

// RegisterDateTimeClasses registers DateTime, DateTimeZone, DateTimeImmutable classes
// and date_create() / date_create_immutable() functions.
// Classes are created only once (thread-safe) to prevent instanceof failures.
func RegisterDateTimeClasses(env *object.Environment) {
	dateTimeClassesOnce.Do(func() {
		sharedDTClass = NewDateTimeClass()
		sharedDTZClass = NewDateTimeZoneClass()
		sharedDTIClass = NewDateTimeImmutableClass()

		sharedDateIntervalClass = &object.Class{
			Name:             "DateInterval",
			Methods:          make(map[string]*object.Function),
			StaticMethods:    make(map[string]*object.Function),
			Properties:       make(map[string]object.Object),
			MethodVisibility: make(map[string]int),
			PropVisibility:   make(map[string]int),
		}

		// DateInterval::__construct($duration) - parse ISO 8601 duration
		sharedDateIntervalClass.Methods["__construct"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
			spec := "P0Y"
			if len(params.Args) >= 1 {
				spec = params.Args[0].ToPHPString()
			}

			y, m, d, h, mi, s, f := parseDateIntervalSpec(spec)
			params.Instance.Properties["y"] = &object.Integer{Value: int64(y)}
			params.Instance.Properties["m"] = &object.Integer{Value: int64(m)}
			params.Instance.Properties["d"] = &object.Integer{Value: int64(d)}
			params.Instance.Properties["h"] = &object.Integer{Value: int64(h)}
			params.Instance.Properties["i"] = &object.Integer{Value: int64(mi)}
			params.Instance.Properties["s"] = &object.Integer{Value: int64(s)}
			params.Instance.Properties["f"] = &object.Float{Value: f}
			params.Instance.Properties["invert"] = &object.Integer{Value: 0}
			params.Instance.Properties["days"] = object.FALSE
			return object.NULL
		}, nil)

		// DateInterval::format($format) - format the interval
		sharedDateIntervalClass.Methods["format"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: ""}
			}
			format := params.Args[0].ToPHPString()
			return &object.String{Value: formatDateInterval(params.Instance, format)}
		}, nil)

		// DateInterval::createFromDateString($time) static method
		sharedDateIntervalClass.StaticMethods["createfromdatestring"] = object.NewBuiltinMethod(func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			// Simple stub: return a zero interval
			inst := &object.Instance{
				Class:      sharedDateIntervalClass,
				Properties: make(map[string]object.Object),
			}
			inst.Properties["y"] = &object.Integer{Value: 0}
			inst.Properties["m"] = &object.Integer{Value: 0}
			inst.Properties["d"] = &object.Integer{Value: 0}
			inst.Properties["h"] = &object.Integer{Value: 0}
			inst.Properties["i"] = &object.Integer{Value: 0}
			inst.Properties["s"] = &object.Integer{Value: 0}
			inst.Properties["f"] = &object.Float{Value: 0}
			inst.Properties["invert"] = &object.Integer{Value: 0}
			inst.Properties["days"] = object.FALSE
			return inst
		}, nil)
	})

	env.SetClass("DateTime", sharedDTClass)
	env.SetClass("DateTimeZone", sharedDTZClass)
	env.SetClass("DateTimeImmutable", sharedDTIClass)
	env.SetClass("DateInterval", sharedDateIntervalClass)

	// DateTimeInterface - stub interface for type checks
	dtInterface := &object.Interface{
		Name: "DateTimeInterface",
		Constants: map[string]object.Object{
			"ATOM":             &object.String{Value: "Y-m-d\\TH:i:sP"},
			"COOKIE":           &object.String{Value: "l, d-M-Y H:i:s T"},
			"ISO8601":          &object.String{Value: "Y-m-d\\TH:i:sO"},
			"RFC822":           &object.String{Value: "D, d M y H:i:s O"},
			"RFC850":           &object.String{Value: "l, d-M-y H:i:s T"},
			"RFC1036":          &object.String{Value: "D, d M y H:i:s O"},
			"RFC1123":          &object.String{Value: "D, d M Y H:i:s O"},
			"RFC7231":          &object.String{Value: "D, d M Y H:i:s \\G\\M\\T"},
			"RFC2822":          &object.String{Value: "D, d M Y H:i:s O"},
			"RFC3339":          &object.String{Value: "Y-m-d\\TH:i:sP"},
			"RFC3339_EXTENDED": &object.String{Value: "Y-m-d\\TH:i:s.vP"},
			"RSS":              &object.String{Value: "D, d M Y H:i:s O"},
			"W3C":              &object.String{Value: "Y-m-d\\TH:i:sP"},
		},
	}
	env.SetInterface("DateTimeInterface", dtInterface)

	// Procedural aliases
	env.SetBuiltin("date_create", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return dateCreateHelper(params, sharedDTClass)
		},
	})
	env.SetBuiltin("date_create_immutable", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return dateCreateHelper(params, sharedDTIClass)
		},
	})
	env.SetBuiltin("date_format", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			inst, ok := params.Args[0].(*object.Instance)
			if !ok {
				return object.FALSE
			}
			innerParams := object.BuiltinParams{
				Writer:   params.Writer,
				Args:     params.Args[1:],
				Env:      params.Env,
				Instance: inst,
			}
			return dateTimeFormat(innerParams)
		},
	})
	env.SetBuiltin("date_timestamp_get", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			inst, ok := params.Args[0].(*object.Instance)
			if !ok {
				return object.FALSE
			}
			innerParams := object.BuiltinParams{Instance: inst}
			return dateTimeGetTimestamp(innerParams)
		},
	})
	env.SetBuiltin("timezone_open", &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			tz := "UTC"
			if len(params.Args) >= 1 {
				tz = params.Args[0].ToPHPString()
			}
			loc, err := parseDateTimeZone(tz)
			if err != nil {
				return object.FALSE
			}
			inst := &object.Instance{
				Class:        sharedDTZClass,
				Properties:   make(map[string]object.Object),
				InternalData: &DateTimeZoneData{Location: loc},
			}
			inst.Properties["timezone"] = &object.String{Value: tz}
			return inst
		},
	})
	// date_create_from_format / date_create_immutable_from_format
	// These return DateTime/DateTimeImmutable instances (not integers).
	dateCreateFromFormatFn := func(class *object.Class) func(object.BuiltinParams) object.Object {
		return func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 2 {
				return object.FALSE
			}
			phpFmt := params.Args[0].ToPHPString()
			dateStr := params.Args[1].ToPHPString()

			// Determine timezone from optional 3rd arg or default
			var loc *time.Location
			if len(params.Args) >= 3 && params.Args[2] != object.NULL {
				if tzInst, ok := params.Args[2].(*object.Instance); ok {
					if tzData, ok := tzInst.InternalData.(*DateTimeZoneData); ok {
						loc = tzData.Location
					}
				}
			}
			if loc == nil {
				loc = time.UTC
			}

			t, ok := phpCreateFromFormat(phpFmt, dateStr, loc)
			if !ok {
				return object.FALSE
			}

			inst := &object.Instance{
				Class:        class,
				Properties:   make(map[string]object.Object),
				InternalData: &DateTimeData{Time: t},
			}
			return inst
		}
	}
	env.SetBuiltin("date_create_from_format", &object.Builtin{Fn: dateCreateFromFormatFn(sharedDTClass)})
	env.SetBuiltin("date_create_immutable_from_format", &object.Builtin{Fn: dateCreateFromFormatFn(sharedDTIClass)})

	// Register static methods: DateTime::createFromFormat(), DateTimeImmutable::createFromFormat()
	sharedDTClass.StaticMethods["createfromformat"] = object.NewBuiltinMethod(
		func(params object.BuiltinParams) object.Object {
			return dateCreateFromFormatFn(sharedDTClass)(params)
		}, nil)
	sharedDTIClass.StaticMethods["createfromformat"] = object.NewBuiltinMethod(
		func(params object.BuiltinParams) object.Object {
			return dateCreateFromFormatFn(sharedDTIClass)(params)
		}, nil)

	// DateTime::getLastErrors() / DateTimeImmutable::getLastErrors()
	// Returns false when no errors/warnings occurred during last parse.
	getLastErrorsFn := object.NewBuiltinMethod(
		func(params object.BuiltinParams) object.Object {
			return object.FALSE
		}, nil)
	sharedDTClass.StaticMethods["getlasterrors"] = getLastErrorsFn
	sharedDTIClass.StaticMethods["getlasterrors"] = getLastErrorsFn
}

func dateCreateHelper(params object.BuiltinParams, class *object.Class) object.Object {
	dateStr := "now"
	var loc *time.Location

	if len(params.Args) >= 1 && params.Args[0] != object.NULL {
		dateStr = params.Args[0].ToPHPString()
	}
	if len(params.Args) >= 2 && params.Args[1] != object.NULL {
		if tzInst, ok := params.Args[1].(*object.Instance); ok {
			if tzData, ok := tzInst.InternalData.(*DateTimeZoneData); ok {
				loc = tzData.Location
			}
		}
	}
	if loc == nil {
		loc = time.Local
	}

	t, err := parseDateTimeString(dateStr, loc)
	if err != nil {
		return object.FALSE
	}

	inst := &object.Instance{
		Class:        class,
		Properties:   make(map[string]object.Object),
		InternalData: &DateTimeData{Time: t},
	}
	return inst
}

// phpCreateFromFormat implements PHP's DateTime::createFromFormat() semantics.
// It handles ! prefix (reset to epoch), U (Unix timestamp), and
// space-separated component codes like "Y m d H i s".
func phpCreateFromFormat(phpFmt string, dateStr string, loc *time.Location) (time.Time, bool) {
	if loc == nil {
		loc = time.UTC
	}

	// Strip the ! prefix (resets unspecified fields to epoch)
	format := phpFmt
	resetToEpoch := false
	if len(format) > 0 && format[0] == '!' {
		format = format[1:]
		resetToEpoch = true
	}

	// Check if this is a simple Unix timestamp format: "U" or "U u"
	trimmedFmt := strings.TrimSpace(format)
	if trimmedFmt == "U" || trimmedFmt == "U u" {
		parts := strings.Fields(dateStr)
		if len(parts) < 1 {
			return time.Time{}, false
		}
		var unixSec int64
		negative := false
		numStr := parts[0]
		if len(numStr) > 0 && numStr[0] == '-' {
			negative = true
			numStr = numStr[1:]
		}
		for _, c := range numStr {
			if c >= '0' && c <= '9' {
				unixSec = unixSec*10 + int64(c-'0')
			}
		}
		if negative {
			unixSec = -unixSec
		}
		var microSec int64
		if trimmedFmt == "U u" && len(parts) >= 2 {
			for _, c := range parts[1] {
				if c >= '0' && c <= '9' {
					microSec = microSec*10 + int64(c-'0')
				}
			}
			// Pad to 6 digits
			padStr := parts[1]
			for len(padStr) < 6 {
				padStr += "0"
				microSec *= 10
			}
		}
		t := time.Unix(unixSec, microSec*1000).In(loc)
		return t, true
	}

	// Try component-based parsing: format codes separated by spaces
	// e.g., "Y m d H i s" with dateStr "2026 03 03 07 29 13"
	fmtParts := strings.Fields(format)
	dateParts := strings.Fields(dateStr)

	if len(fmtParts) > 1 && len(fmtParts) == len(dateParts) {
		// Component-based parsing
		year, month, day := 1970, 1, 1
		hour, minute, second, microsecond := 0, 0, 0, 0
		parsedLoc := loc

		if !resetToEpoch {
			now := time.Now().In(loc)
			year, month, day = now.Year(), int(now.Month()), now.Day()
			hour, minute, second = now.Hour(), now.Minute(), now.Second()
		}

		for i, code := range fmtParts {
			val := dateParts[i]
			n := parseInt(val)
			switch code {
			case "Y":
				year = n
			case "y":
				year = 2000 + n
				if n >= 70 {
					year = 1900 + n
				}
			case "m":
				month = n
			case "d":
				day = n
			case "H", "G":
				hour = n
			case "h", "g":
				hour = n
			case "i":
				minute = n
			case "s":
				second = n
			case "u":
				// Microseconds: pad to 6 digits
				for len(val) < 6 {
					val += "0"
				}
				microsecond = parseInt(val[:6])
			case "O":
				// Timezone offset like +0000 or Z or UTC
				if val == "Z" || val == "UTC" || val == "GMT" {
					parsedLoc = time.UTC
				} else if len(val) >= 5 && (val[0] == '+' || val[0] == '-') {
					hh := parseInt(val[1:3])
					mm := parseInt(val[3:5])
					offset := hh*3600 + mm*60
					if val[0] == '-' {
						offset = -offset
					}
					parsedLoc = time.FixedZone(val, offset)
				}
			case "D", "M":
				// Day of week abbreviation or month abbreviation - handle month
				if code == "M" {
					monthMap := map[string]int{
						"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "May": 5, "Jun": 6,
						"Jul": 7, "Aug": 8, "Sep": 9, "Oct": 10, "Nov": 11, "Dec": 12,
					}
					if m, ok := monthMap[val]; ok {
						month = m
					}
				}
				// Day abbreviation is ignored for date construction
			}
		}

		t := time.Date(year, time.Month(month), day, hour, minute, second, microsecond*1000, parsedLoc)
		return t, true
	}

	// Fallback: try Go-format conversion for standard format strings
	goFmt := phpDateFormatToGo(phpFmt)
	if goFmt != "" {
		t, err := time.Parse(goFmt, dateStr)
		if err == nil {
			if t.Location() == time.UTC {
				t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), loc)
			}
			return t, true
		}
	}

	// Last resort: try parseDateTimeString
	t, err := parseDateTimeString(dateStr, loc)
	if err == nil {
		return t, true
	}

	return time.Time{}, false
}

// parseInt parses a string to int, returns 0 on failure
func parseInt(s string) int {
	n := 0
	negative := false
	for i, c := range s {
		if c == '-' && i == 0 {
			negative = true
			continue
		}
		if c >= '0' && c <= '9' {
			n = n*10 + int(c-'0')
		}
	}
	if negative {
		return -n
	}
	return n
}

// parseDateIntervalSpec parses an ISO 8601 duration string like "P1Y2M3DT4H5M6S"
// Returns years, months, days, hours, minutes, seconds, fractional seconds
func parseDateIntervalSpec(spec string) (int, int, int, int, int, int, float64) {
	y, m, d, h, mi, s := 0, 0, 0, 0, 0, 0
	var f float64

	if len(spec) == 0 || spec[0] != 'P' {
		return y, m, d, h, mi, s, f
	}

	inTime := false
	num := ""
	for i := 1; i < len(spec); i++ {
		ch := spec[i]
		if ch == 'T' {
			inTime = true
			continue
		}
		if (ch >= '0' && ch <= '9') || ch == '.' {
			num += string(ch)
			continue
		}
		n := parseInt(num)
		num = ""
		switch {
		case ch == 'Y' && !inTime:
			y = n
		case ch == 'M' && !inTime:
			m = n
		case ch == 'W' && !inTime:
			d += n * 7
		case ch == 'D' && !inTime:
			d = n
		case ch == 'H' && inTime:
			h = n
		case ch == 'M' && inTime:
			mi = n
		case ch == 'S' && inTime:
			s = n
		}
	}

	return y, m, d, h, mi, s, f
}

// formatDateInterval formats a DateInterval instance using PHP's format specifiers
// %Y, %M, %D, %H, %I, %S, %R, %r, etc.
func formatDateInterval(inst *object.Instance, format string) string {
	getInt := func(key string) int64 {
		if v, ok := inst.Properties[key]; ok {
			if iv, ok := v.(*object.Integer); ok {
				return iv.Value
			}
		}
		return 0
	}

	result := make([]byte, 0, len(format)*2)
	for i := 0; i < len(format); i++ {
		if format[i] == '%' && i+1 < len(format) {
			i++
			switch format[i] {
			case 'Y':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("y")))...)
			case 'y':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("y")))...)
			case 'M':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("m")))...)
			case 'm':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("m")))...)
			case 'D':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("d")))...)
			case 'd':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("d")))...)
			case 'H':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("h")))...)
			case 'h':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("h")))...)
			case 'I':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("i")))...)
			case 'i':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("i")))...)
			case 'S':
				result = append(result, []byte(fmt.Sprintf("%02d", getInt("s")))...)
			case 's':
				result = append(result, []byte(fmt.Sprintf("%d", getInt("s")))...)
			case 'R':
				if getInt("invert") != 0 {
					result = append(result, '-')
				} else {
					result = append(result, '+')
				}
			case 'r':
				if getInt("invert") != 0 {
					result = append(result, '-')
				}
			case '%':
				result = append(result, '%')
			default:
				result = append(result, '%', format[i])
			}
		} else {
			result = append(result, format[i])
		}
	}

	return string(result)
}
