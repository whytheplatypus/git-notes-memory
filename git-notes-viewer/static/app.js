// Filters the notes on the page as you type.
const form = document.getElementById("filter");
const links = new Map(
	[...document.querySelectorAll(".contents li a")].map((link) => [
		decodeURIComponent(link.hash.slice(1)),
		link,
	]),
);
const notes = [...document.querySelectorAll("article")].map((element) => ({
	element,
	link: links.get(element.id),
	text: element.textContent.toLowerCase(),
}));

function applyFilter() {
	const text = form.elements.text.value.trim().toLowerCase();
	const status = form.elements.status.value;
	for (const note of notes) {
		const statusMatches = !status || note.element.dataset.status === status;
		const hidden = !statusMatches || !note.text.includes(text);
		note.element.hidden = hidden;
		if (note.link) note.link.hidden = hidden;
	}
}

form.addEventListener("input", applyFilter);
form.addEventListener("submit", (event) => event.preventDefault());
form.hidden = false;
applyFilter();
