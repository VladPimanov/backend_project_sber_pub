package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"os"

	_ "github.com/lib/pq"
)

type FeatureCollection struct {
	Type     string     `json:"type"`
	Features []*Feature `json:"features"`
}

type Feature struct {
	Type       string            `json:"type"`
	Properties interface{}       `json:"properties"`
	Geometry   Geometry          `json:"geometry"`
}

type FeatureProperties struct {
	QuarterID                    string  `json:"quarter_id"`
	Area                         float64 `json:"area"`
	Population                   int     `json:"population"`
	GreatParksCount              int     `json:"great_parks_count"`
	GreatParksArea               float64 `json:"great_parks_area"`
	GreatParksNDVI               float64 `json:"great_parks_ndvi"`
	GoodParksCount               int     `json:"good_parks_count"`
	GoodParksArea                float64 `json:"good_parks_area"`
	GoodParksNDVI                float64 `json:"good_parks_ndvi"`
	OkParksCount                 int     `json:"ok_parks_count"`
	OkParksArea                  float64 `json:"ok_parks_area"`
	OkParksNDVI                  float64 `json:"ok_parks_ndvi"`
	GeneralNDVI                  float64 `json:"general_ndvi"`
	GeneralArea                  float64 `json:"general_area"`
	PopulationDensityPerGreenZone float64 `json:"population_density_per_green_zone"`
	GeneralPopulationDensity     float64 `json:"general_population_density"`
	GreatParksDensity            float64 `json:"great_parks_density"`
	GoodParksDensity             float64 `json:"good_parks_density"`
	OkParksDensity               float64 `json:"ok_parks_density"`
	Quality                      float64 `json:"quality"`
}

type Geometry struct {
	Type        string      `json:"type"`
	Coordinates interface{} `json:"coordinates"`
}

func cors(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "*")
		w.Header().Set("Access-Control-Allow-Methods", "*")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		next(w, r)
	}
}

type RoadProperties struct {
	ID         int `json:"id"`
	GoodNum    int `json:"good_num"`
	RegularNum int `json:"regular_num"`
	BadNum     int `json:"bad_num"`
}

func getRoads(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		city := strings.ToLower(r.URL.Query().Get("city"))
		if city == "" {
			http.Error(w, "city param required", 400)
			return
		}

		query := `
		SELECT 
			rd.id,
			COALESCE(rd.good_num, 0),
			COALESCE(rd.regular_num, 0),
			COALESCE(rd.bad_num, 0),
			ST_AsGeoJSON(rd.geom_curve) as geojson
		FROM roads rd
		JOIN cities c ON rd.city_id = c.city_id
		WHERE LOWER(c.name) = $1
			AND rd.geom_curve IS NOT NULL
		`

		rows, err := db.Query(query, city)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()

		fc := FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{},
		}

		for rows.Next() {
			var (
				id         int
				goodNum    int
				regularNum int
				badNum     int
				geomJSON   string
			)

			err := rows.Scan(
				&id,
				&goodNum,
				&regularNum,
				&badNum,
				&geomJSON,
			)
			if err != nil {
				continue
			}

			var geom Geometry
			if err := json.Unmarshal([]byte(geomJSON), &geom); err != nil {
				continue
			}

			props := RoadProperties{
				ID:         id,
				GoodNum:    goodNum,
				RegularNum: regularNum,
				BadNum:     badNum,
			}

			fc.Features = append(fc.Features, &Feature{
				Type:       "Feature",
				Properties: props,
				Geometry:   geom,
			})
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(fc)
	}
}




func getGreenZones(db *sql.DB) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        city := strings.ToLower(r.URL.Query().Get("city"))
        if city == "" {
            http.Error(w, "city param required", 400)
            return
        }

        query := `
        SELECT 
            gz.id,
            gz.area,
            gz.ndvi,
            ST_AsGeoJSON(gz.coords) as geojson
        FROM green_zones gz
        JOIN cities c ON gz.city_id = c.city_id
        WHERE LOWER(c.name) = $1
        ORDER BY gz.ndvi DESC NULLS LAST
        `

        rows, err := db.Query(query, city)
        if err != nil {
            http.Error(w, err.Error(), 500)
            return
        }
        defer rows.Close()

        fc := FeatureCollection{
            Type:     "FeatureCollection",
            Features: []*Feature{},
        }

        for rows.Next() {
            var (
                id       string
                area     sql.NullFloat64
                ndvi     sql.NullFloat64
                geomJSON string
            )

            err := rows.Scan(&id, &area, &ndvi, &geomJSON)
            if err != nil {
                log.Println("scan error:", err)
                continue
            }

            var geom Geometry
            if err := json.Unmarshal([]byte(geomJSON), &geom); err != nil {
                log.Println("geom unmarshal error:", err)
                continue
            }

            props := GreenZoneProperties{
                ID:           id,
                Area:         area.Float64,
                NDVI:         ndvi.Float64,
                QualityClass: getQualityClass(ndvi.Float64),
                Color:        getColorByNDVI(ndvi.Float64),
            }

            fc.Features = append(fc.Features, &Feature{
                Type:       "Feature",
                Properties: props,
                Geometry:   geom,
            })
        }

        if err = rows.Err(); err != nil {
            http.Error(w, err.Error(), 500)
            return
        }

        w.Header().Set("Content-Type", "application/json")
        json.NewEncoder(w).Encode(fc)
    }
}

// GreenZoneProperties структура свойств для зеленой зоны
type GreenZoneProperties struct {
    ID           string  `json:"id"`
    Area         float64 `json:"area"`
    NDVI         float64 `json:"ndvi"`
    QualityClass string  `json:"quality_class"`
    Color        string  `json:"color"`
}

// getQualityClass возвращает класс качества на основе NDVI
func getQualityClass(ndvi float64) string {
	switch {
	case ndvi >= 0.6:
		return "high"
	case ndvi >= 0.4:
		return "good"
	case ndvi >= 0.2:
		return "medium"
	case ndvi >= 0:
		return "low"
	default:
		return "very_low"
	}
}

// getColorByNDVI возвращает цвет для отображения на карте на основе NDVI
func getColorByNDVI(ndvi float64) string {
	switch {
	case ndvi >= 0.6:
		return "#1a9850" // темно-зеленый - высокая растительность
	case ndvi >= 0.4:
		return "#66bd63" // зеленый - хорошая растительность
	case ndvi >= 0.2:
		return "#a6d96a" // светло-зеленый - средняя растительность
	case ndvi >= 0:
		return "#ffffbf" // желтый - низкая растительность
	default:
		return "#fee08b" // оранжевый - отсутствие растительности / вода
	}
}


func getQuarters(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {

		city := strings.ToLower(r.URL.Query().Get("city"))
		if city == "" {
			http.Error(w, "city param required", 400)
			return
		}

		query := `
		SELECT 
    q.id,
    q.population,
    q.area,
    COALESCE(q.quality::float8, 0),
    q.coords,
    
    -- общая статистика (все зеленые зоны в радиусе 1500м)
    COALESCE(SUM(gz.area), 0) as total_green_area,
    COALESCE(AVG(gz.ndvi), 0) as avg_ndvi,

    -- great (расстояние <= 400м)
    COUNT(DISTINCT gz.id) FILTER (WHERE d.length_curve_line <= 400) as great_count,
    COALESCE(SUM(gz.area) FILTER (WHERE d.length_curve_line <= 400), 0) as great_area,
    COALESCE(AVG(gz.ndvi) FILTER (WHERE d.length_curve_line <= 400), 0) as great_ndvi,

    -- good (расстояние между 400 и 800м)
    COUNT(DISTINCT gz.id) FILTER (WHERE d.length_curve_line > 400 AND d.length_curve_line <= 800) as good_count,
    COALESCE(SUM(gz.area) FILTER (WHERE d.length_curve_line > 400 AND d.length_curve_line <= 800), 0) as good_area,
    COALESCE(AVG(gz.ndvi) FILTER (WHERE d.length_curve_line > 400 AND d.length_curve_line <= 800), 0) as good_ndvi,

    -- ok (расстояние между 800 и 1500м)
    COUNT(DISTINCT gz.id) FILTER (WHERE d.length_curve_line > 800 AND d.length_curve_line <= 1500) as ok_count,
    COALESCE(SUM(gz.area) FILTER (WHERE d.length_curve_line > 800 AND d.length_curve_line <= 1500), 0) as ok_area,
    COALESCE(AVG(gz.ndvi) FILTER (WHERE d.length_curve_line > 800 AND d.length_curve_line <= 1500), 0) as ok_ndvi,

    ST_AsGeoJSON(q.coords)

FROM quarters q
JOIN cities c ON q.city_id = c.city_id
LEFT JOIN distances d ON q.id = d.quarter_id
LEFT JOIN green_zones gz ON d.green_zone_id = gz.id

WHERE LOWER(c.name) = $1
    AND (d.is_processed = true OR d.is_processed IS NULL)
    
GROUP BY q.id, q.population, q.area, q.quality, q.coords
		`

		rows, err := db.Query(query, city)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		defer rows.Close()

		fc := FeatureCollection{
			Type:     "FeatureCollection",
			Features: []*Feature{},
		}

		for rows.Next() {

			var (
				id string
				population int
				area, quality float64
				totalGreenArea, avgNDVI float64

				greatCount int
				greatArea, greatNDVI float64

				goodCount int
				goodArea, goodNDVI float64

				okCount int
				okArea, okNDVI float64

				geomJSON string
			)

			err := rows.Scan(
				&id,
				&population,
				&area,
				&quality,
				new(interface{}), // coords (не нужен напрямую)

				&totalGreenArea,
				&avgNDVI,

				&greatCount,
				&greatArea,
				&greatNDVI,

				&goodCount,
				&goodArea,
				&goodNDVI,

				&okCount,
				&okArea,
				&okNDVI,

				&geomJSON,
			)

			if err != nil {
				log.Println("scan error:", err)
				continue
			}

			var geom Geometry
			if err := json.Unmarshal([]byte(geomJSON), &geom); err != nil {
				continue
			}

			totalZones := greatCount + goodCount + okCount

			props := FeatureProperties{
				QuarterID: id,
				Area:      area,
				Population: population,

				GreatParksCount: greatCount,
				GreatParksArea:  greatArea,
				GreatParksNDVI:  greatNDVI,

				GoodParksCount: goodCount,
				GoodParksArea:  goodArea,
				GoodParksNDVI:  goodNDVI,

				OkParksCount: okCount,
				OkParksArea:  okArea,
				OkParksNDVI:  okNDVI,

				GeneralNDVI: avgNDVI,
				GeneralArea: totalGreenArea,

				Quality: quality,
			}

			// расчёты
			if totalZones > 0 {
				props.PopulationDensityPerGreenZone = float64(population) / float64(totalZones)
			}

			if area > 0 {
				props.GeneralPopulationDensity = float64(population) / area
				props.GreatParksDensity = greatArea / area
				props.GoodParksDensity = goodArea / area
				props.OkParksDensity = okArea / area
			}

			feature := &Feature{
				Type:       "Feature",
				Properties: props,
				Geometry:   geom,
			}

			fc.Features = append(fc.Features, feature)
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(fc)
	}
}



func main() {
	connStr := "connStr"

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal(err)
	}

	if err := db.Ping(); err != nil {
		log.Fatal(err)
	}

	fmt.Println("DB connected")

	http.HandleFunc("/quarters", cors(getQuarters(db)))
	http.HandleFunc("/green-zones", cors(getGreenZones(db))) // новый эндпоинт
	http.HandleFunc("/roads", cors(getRoads(db)))
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Fatal(http.ListenAndServe(":"+port, nil))
}