package web

type activityLabel struct {
	group int
	name  string
}

var activityLabels = []activityLabel{
	{1, "очень низкая: сидячая работа"},
	{2, "низкая: лёгкий труд"},
	{3, "средняя: работа на ногах"},
	{4, "высокая: тяжёлый физический труд"},
}
