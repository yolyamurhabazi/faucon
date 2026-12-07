<div class="ui-comment {{ !empty($className) ? $className : '' }}">
    <x-user-avatar :user="$commentCreator" :size="36" />
    <div class="ui-comment__content">
        <div class="ui-comment__bubble">
            <div class="ui-comment__header">
                <div><strong class="font-13 text-dark">{{ $commentCreator->full_name }}</strong>

                @if(!empty($showRate))
                    @include('design_1.web.components.rate', [
                         'rate' => $comment->rates,
                         'rateCount' => false,
                         'rateClassName' => 'mt-4'
                     ])
                @else<span class="font-10 text-gray-500 ml-6">{{ $commentCreator->role->caption }}</span>@endif</div>
                <span class="font-10 text-gray-500">{{ dateTimeFormat($comment->created_at, 'j M Y H:i') }}</span>
            </div>
            <div class="mt-5 font-13">{!! clean($description, 'description') !!}</div>
        </div>
        <div class="ui-comment__actions">
            <div class="actions-dropdown position-relative d-flex justify-content-end align-items-center">
                <x-action-button icon="more" :label="trans('ui.more_actions')" type="button" compact class="btn-transparent text-gray-500" icon-size="17" />

                <div class="actions-dropdown__dropdown-menu dropdown-menu-top-32">
                    <ul class="my-8">

                        <li class="actions-dropdown__dropdown-menu-item">
                            <x-action-button icon="message-text" :label="trans('panel.reply')" type="button" class="js-reply-review justify-content-start" data-review="{{ $replyItemId }}" icon-size="16" />
                        </li>

                        @if(auth()->check() and auth()->user()->id == $commentCreator->id)
                            <li class="actions-dropdown__dropdown-menu-item">
                                <x-action-button tag="a" icon="trash" :label="trans('public.delete')" href="{{ $deleteUrlPrefix }}/{{ $comment->id }}/delete" variant="danger" class="delete-action text-danger justify-content-start" icon-size="16" />
                            </li>
                        @endif

                    </ul>
                </div>
            </div>
        </div>
    @if(!empty($replies) and count($replies))
        <div class="ui-comment__replies">
            @foreach($replies as $replyRow)
                @include('design_1.web.components.reviews.review', [
                    'comment' => $replyRow,
                    'commentCreator' => $replyRow->user,
                    'replies' => null,
                    'description' => $replyRow->comment,
                    'replyItemId' => $replyItemId,
                    'showRate' => false,
                    'deleteUrlPrefix' => "/comments",
                    'className' => 'ui-comment--reply',
                ])
            @endforeach
        </div>
    @endif
    </div>
</div>
