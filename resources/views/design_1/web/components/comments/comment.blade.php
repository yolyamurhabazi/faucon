<div class="ui-comment {{ $className ?? '' }}">
    <x-user-avatar :user="$comment->user" :size="36" />
    <div class="ui-comment__content">
        <div class="ui-comment__bubble">
            <div class="ui-comment__header">
                <div><strong class="font-13 text-dark">{{ $comment->user->full_name }}</strong><span class="font-10 text-gray-500 ml-6">{{ $comment->user->role->caption }}</span></div>
                <span class="font-10 text-gray-500">{{ dateTimeFormat($comment->created_at, 'j M Y') }}</span>
            </div>
            <div class="mt-5 font-13">{!! clean($comment->comment, 'comment') !!}</div>
        </div>

        <div class="ui-comment__actions">
            <div class="actions-dropdown position-relative d-flex justify-content-end align-items-center">
                <x-action-button icon="more" :label="trans('ui.more_actions')" type="button" compact class="btn-transparent text-gray-500" icon-size="17" />

                <div class="actions-dropdown__dropdown-menu dropdown-menu-top-32">
                    <ul class="my-8">

                        <li class="actions-dropdown__dropdown-menu-item">
                            <x-action-button icon="message-text" :label="trans('panel.reply')" type="button" class="js-reply-comment justify-content-start" data-comment="{{ $mainCommentId }}" data-item="{{ $commentForItemId }}" data-item-name="{{ $commentForItemName }}" icon-size="16" />
                        </li>

                        <li class="actions-dropdown__dropdown-menu-item">
                            <x-action-button icon="flag" :label="trans('panel.report')" type="button" class="js-report-comment justify-content-start" data-comment="{{ $comment->id }}" data-item="{{ $commentForItemId }}" data-item-name="{{ $commentForItemName }}" icon-size="16" />
                        </li>

                        @if(auth()->check() and auth()->user()->id == $comment->user_id)
                            <li class="actions-dropdown__dropdown-menu-item">
                                <x-action-button tag="a" icon="trash" :label="trans('public.delete')" href="/comments/{{ $comment->id }}/delete" variant="danger" class="delete-action text-danger justify-content-start" icon-size="16" />
                            </li>
                        @endif

                    </ul>
                </div>
            </div>
        </div>

    @if(!empty($replies) and count($replies))
        <div class="ui-comment__replies">
            @foreach($replies as $replyRow)
                @include('design_1.web.components.comments.comment', [
                    'comment' => $replyRow,
                    'replies' => null,
                    'mainCommentId' => $mainCommentId,
                    'commentForItemId' => $commentForItemId,
                    'commentForItemName' => $commentForItemName,
                    'className' => 'ui-comment--reply',
                ])
            @endforeach
        </div>
    @endif
    </div>
</div>
