package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed settings.yml
var settingsBinary []byte

var userId int
var settings Settings
var exerciseMap map[int]Exercise

type RankInfo struct {
	Rank    string `yaml:"rank"`
	Speed   int    `yaml:"speed"`
	Mistake int    `yaml:"mistake"`
	Image   string `yaml:"image"`
}

type Exercise struct {
	ID        int        `yaml:"id"`
	Name      string     `yaml:"name"`
	RankInfos []RankInfo `yaml:"rankinfos"`
}

type Settings struct {
	Exercises []Exercise `yaml:"exercises"`
}

type Vocabulary struct {
	GameType struct {
		Id       int    `json:"id"`
		Name     string `json:"name"`
		NumRaces int    `json:"num_races"`
	}

	Info struct {
		BestSpeed int `json:"best_speed"`
	}

	BestSpeedPost struct {
		Message struct {
			Speed  int `json:"speed"`
			Errors int `json:"errors"`
		} `json:"message"`
	} `json:"best_speed_post"`
}

type Statistic struct {
	ImageURL       string
	VocabularyID   string
	Score          int
	Need           int
	Left           int
	Total          int
	ErrorsOnRecord int
}

func (s Statistic) String() string {
	return fmt.Sprintf(
		`[![#](%s)](http://klavogonki.ru/create/?gametype=voc&voc=%s&type=practice&level_from=1&level_to=9&timeout=5&submit=1 'Рекорд: %d
Требуется: %d
Осталось: %d
Пробег: %d
Ошибок на рекорде: %d')`,
		s.ImageURL,
		s.VocabularyID,
		s.Score,
		s.Need,
		s.Left,
		s.Total,
		s.ErrorsOnRecord,
	)
}

func init() {
	initUser()
	initSettings()
}

func initSettings() {
	err := yaml.Unmarshal(settingsBinary, &settings)
	if err != nil {
		logError("Ошибка при загрузке настроек:", err)
		panic(err)
	}

	exerciseMap = generateExerciseMap()

	log.Println("Настройки успешно загружены")
}

func initUser() {
	file, err := os.Open("user.txt")
	if err != nil {
		logError("Ошибка при открытии файла user.txt:", err)
		panic(err)
	}

	defer file.Close()

	scanner := bufio.NewScanner(file)

	if scanner.Scan() {
		line := scanner.Text()
		number, err := strconv.Atoi(line)

		if err != nil {
			logError("Ошибка при чтении user ID из файла user.txt:", err)
			panic(err)
		}

		userId = number

	}

	if err := scanner.Err(); err != nil {
		logError("Ошибка при сканировании файла user.txt:", err)
		panic(err)
	}

	log.Println("Получен user ID:", userId)
}

func logError(message string, err error) {
	log.Println(message, err)

	fmt.Println("Нажмите Enter, чтобы выйти...")
	fmt.Scanln()
	os.Exit(1)
}

func main() {
	log.Println("Начинаю генерацию...")

	saveToFile(convertStatisticsToString(generateStatistics(userId)))

	log.Println("Генерация завершена")
	fmt.Println("Нажмите Enter, чтобы выйти...")
	fmt.Scanln()
}

func saveToFile(text string) {
	filename := fmt.Sprintf("record-%d.txt", userId)
	err := os.WriteFile(filename, []byte(text), 0644)

	if err != nil {
		logError("Ошибка при записи файла record:", err)
		panic(err)
	}

	log.Println("Файл record успешно сохранён:", filename)
}

func generateStatisticsSummary(statistiscs []Statistic) string {
	recordSum := 0
	runSum := 0

	for _, stat := range statistiscs {
		recordSum += stat.Score
		runSum += stat.Total
	}

	return fmt.Sprintf(
		`[![#](http://i.imgur.com/IoBKEbu.png)](http://klavogonki.ru/create/?gametype=normal&type=practice&level_from=1&level_to=9&timeout=5&submit=1 'Сумма рекордов: %d
Суммарный пробег: %d')`,
		recordSum,
		runSum,
	)
}

func convertStatisticsToString(stats []Statistic) string {
	var r strings.Builder

	for _, stat := range stats {
		r.WriteString(stat.String())
	}

	r.WriteString(generateStatisticsSummary(stats))

	log.Println("Данные для записи успешно сгенерированы")

	return r.String()
}

func generateExerciseMap() map[int]Exercise {
	exerciseMap := make(map[int]Exercise)

	for _, exercise := range settings.Exercises {
		exerciseMap[exercise.ID] = exercise
	}

	return exerciseMap
}

func generateStatistics(userId int) []Statistic {
	log.Println("Генерирую статистику...")

	passed := getPassed(userId)
	var result []Statistic

	for _, exercise := range settings.Exercises {
		_, exists := passed[exercise.ID]
		if exists {
			result = append(result, generateStatisticForExercise(userId, exercise))
		} else {
			result = append(result, emptyStatistic(exercise))
		}
	}

	return result
}

func emptyStatistic(exercise Exercise) Statistic {
	return Statistic{
		ImageURL:       exercise.RankInfos[0].Image,
		VocabularyID:   fmt.Sprintf("%d", exercise.ID),
		Score:          0,
		Need:           0,
		Left:           0,
		Total:          0,
		ErrorsOnRecord: 0,
	}
}

func generateStatisticForExercise(userId int, exercise Exercise) Statistic {
	vocabulary, err := getVoc(userId, exercise.ID)
	if err != nil {
		logError("Ошибка при создании статистики для упражнения:", err)
		panic(err)
	}

	rankInfo, exists := getRankInfoBySpeed(exercise, vocabulary)

	if exists {
		return Statistic{
			ImageURL:       rankInfo.Image,
			VocabularyID:   fmt.Sprintf("%d", exercise.ID),
			Score:          vocabulary.BestSpeedPost.Message.Speed,
			Need:           rankInfo.Speed,
			Left:           rankInfo.Speed - vocabulary.BestSpeedPost.Message.Speed,
			Total:          vocabulary.GameType.NumRaces,
			ErrorsOnRecord: vocabulary.BestSpeedPost.Message.Errors,
		}
	}

	return emptyStatistic(exercise)
}

func getRankInfoBySpeed(exercise Exercise, vocabulary Vocabulary) (RankInfo, bool) {
	speed := vocabulary.BestSpeedPost.Message.Speed

	for i := 0; i < len(exercise.RankInfos); i++ {
		rankInfo := exercise.RankInfos[i]

		if speed < rankInfo.Speed {
			return rankInfo, true
		}

		if rankInfo.Rank == "Тахион" && speed >= rankInfo.Speed {
			return rankInfo, true
		}
	}

	return RankInfo{}, false
}

func getPassed(userId int) map[int]struct{} {
	log.Println("Получаю данные о пройденных упражнениях...")

	stats, err := getStats(userId)
	if err != nil {
		logError("Ошибка при получении данных о пройденных упражнениях:", err)
		panic(err)
	}

	passed := make(map[int]struct{})

	for _, value := range stats["gametypes"].(map[string]any) {
		id := value.(map[string]any)["id"]

		if id == nil {
			continue
		}

		dictId := int(id.(float64))

		if _, ok := exerciseMap[dictId]; ok {
			passed[dictId] = struct{}{}
		}
	}

	log.Println("Данные о пройденных упражнениях успешно получены")

	return passed
}

func getStats(userId int) (map[string]any, error) {
	url := fmt.Sprintf(
		"https://klavogonki.ru/api/profile/get-stats-overview?userId=%d",
		userId,
	)

	resp, err := http.Get(url)
	if err != nil {
		logError("Ошибка при получении статистики:", err)
		return nil, err
	}
	defer resp.Body.Close()

	var result map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		logError("Ошибка при декодировании JSON статистики:", err)
		return nil, err
	}

	log.Println("Статистика успешно получена")

	return result, nil
}

func getVoc(userId int, vocabulary int) (Vocabulary, error) {
	url := fmt.Sprintf(
		"https://klavogonki.ru/api/profile/get-stats-details?userId=%d&gametype=voc-%d",
		userId,
		vocabulary,
	)

	resp, err := http.Get(url)
	if err != nil {
		logError("Ошибка при получении данных о словаре:", err)
		return Vocabulary{}, err
	}

	defer resp.Body.Close()

	var result Vocabulary
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		logError("Ошибка при декодировании JSON данных о словаре:", err)
		return Vocabulary{}, err
	}

	log.Println("Успешно получены данные о словаре: ", exerciseMap[vocabulary].Name)

	return result, nil
}
