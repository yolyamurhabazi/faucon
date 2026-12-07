(function ($) {
    "use strict";


    $('body').on('click', '#followToggle', function (e) {
        e.preventDefault();

        const $this = $(this);
        const $followersCount = $('.js-user-profile-followers-count');

        if ($this.prop('disabled')) return;
        const wasFollowing = $this.hasClass('is-active');
        const previousLabel = $this.find('.ui-action__label').text();
        const nextState = !wasFollowing;
        $this.addClass('loadingbar').prop('disabled', true).toggleClass('is-active', nextState).attr('aria-pressed', nextState ? 'true' : 'false');
        $this.removeClass('btn-primary btn-danger').addClass(nextState ? 'btn-danger' : 'btn-primary');
        $this.find('.ui-action__label').text(nextState ? $this.data('unfollow-label') : $this.data('follow-label'));
        const user_id = $this.attr('data-user-id');

        const path = '/users/' + user_id + '/follow';
        const key = window.crypto?.randomUUID?.() || `${Date.now()}-${Math.random()}`;

        window.ajaxRequest(path, {method: 'POST', headers: {'Idempotency-Key': key}}).then(function (result) {
            if (result && result.code === 200) {
                $this.toggleClass('is-active', result.follow).attr('aria-pressed', result.follow ? 'true' : 'false');
                $this.removeClass('btn-primary btn-danger').addClass(result.follow ? 'btn-danger' : 'btn-primary');
                $this.find('.ui-action__label').text(result.follow ? $this.data('unfollow-label') : $this.data('follow-label'));
                $followersCount.html(result.followers);
            }
        }).catch(function (error) {
            $this.toggleClass('is-active', wasFollowing).attr('aria-pressed', wasFollowing ? 'true' : 'false');
            $this.removeClass('btn-primary btn-danger').addClass(wasFollowing ? 'btn-danger' : 'btn-primary');
            $this.find('.ui-action__label').text(previousLabel);
            if (error.status === 401) window.location.href = '/login?redirect=' + encodeURIComponent(window.location.pathname);
            else if (window.showToast) window.showToast('error', '', error.message);
        }).finally(function () {
            $this.removeClass('loadingbar').prop('disabled', false);
        });
    });

    /**************
     * Send Message
     * **********/

    $('body').on('click', '.js-send-message', function (e) {
        e.preventDefault();

        const path = $(this).attr('data-path');

        handleBasicModal(path, sendMessageLang, function (result, $body, $footer) {

            const footerHtml = `<div class="d-flex align-items-center justify-content-end">
                    <button type="button" class="js-send-message-submit btn btn-sm btn-primary">${sendMessageLang}</button>
                </div>`;
            $footer.html(footerHtml);

            refreshCaptcha()

        }, '', '32rem')

    });

    $('body').on('click', '.js-send-message-submit', function (e) {
        e.preventDefault();

        const $this = $(this);
        const $form = $this.closest('.js-custom-modal').find('form');
        const path = $form.attr('action');

        handleSendRequestItemForm($form, $this, path)
    });

    // Courses
    var tabsLoadMore = {}

    $('body').on('click', '.js-profile-tab-load-more-btn', function (e) {
        e.preventDefault();

        const $this = $(this)
        const elId = $this.attr('data-el');
        const path = $this.attr('data-path');
        const $row = $(`#${elId}`)

        if (typeof tabsLoadMore[elId] === "undefined") {
            tabsLoadMore[elId] = {
                page: 1
            }
        }

        const page = tabsLoadMore[elId].page + 1;

        const data = {
            page: page
        }

        $this.addClass('loadingbar').prop('disabled', true);

        $.post(path, data, function (result) {
            if (result) {
                tabsLoadMore[elId].page = page;

                if (result.data) {
                    $row.append(result.data)
                }

                if (!result.has_more_item) {
                    $this.parent().remove()
                }
            }
        }).always(function () {
            $this.removeClass('loadingbar').prop('disabled', false);
        })
    })


    /*******
    * Calendar
    *  */



})(jQuery)
