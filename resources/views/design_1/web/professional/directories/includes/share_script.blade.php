<script>
    document.addEventListener('click', function (event) {
        var button = event.target.closest('.js-share-professional');
        if (!button) return;
        var data = { title: button.dataset.title, url: button.dataset.url };
        if (navigator.share) {
            navigator.share(data).catch(function () {});
            return;
        }
        navigator.clipboard.writeText(data.url).then(function () {
            var original = button.textContent;
            button.textContent = @json(trans('ecosystem.link_copied'));
            window.setTimeout(function () { button.textContent = original; }, 1600);
        });
    });
</script>
