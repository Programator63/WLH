// Запуск: первая отрисовка и опрос состояния.
route();
refresh();
setInterval(refresh, 2000);
setInterval(loadLog, 1000);
