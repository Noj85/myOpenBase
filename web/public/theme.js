(function () {
  try {
    var saved = localStorage.getItem("myopenbase-theme")
    if (saved === "light" || saved === "dark") document.documentElement.dataset.theme = saved
  } catch (e) {}
})()
