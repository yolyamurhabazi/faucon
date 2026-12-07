<tr>
    <td class="text-left">
        <div class="user-inline-avatar d-flex align-items-center">
            <x-user-avatar :user="$comment->user" :size="36" />
            <span class="user-name ml-8 text-dark">{{ $comment->user->full_name }}</span>
        </div>
    </td>

    <td class="text-left" width="35%">
        <a href="{{ $comment->blog->getUrl() }}" target="_blank" class="text-dark">{{ $comment->blog->title }}</a>
    </td>

    <td class="text-center">
        <input type="hidden" id="commentDescription{{ $comment->id }}" value="{{ nl2br($comment->comment) }}">
        <x-action-button icon="eye" :label="trans('public.view')" type="button" compact data-comment-id="{{ $comment->id }}" class="js-view-comment btn btn-sm btn-gray" icon-size="16" />
    </td>

    <td class="text-center">
        @if($comment->status == 'active')
            <span class="d-inline-flex-center px-8 py-6 rounded-8 font-12 bg-success-20 text-success">{{ trans('public.active') }}</span>
        @else
            <span class="d-inline-flex-center px-8 py-6 rounded-8 font-12 bg-warning-20 text-warning">{{ trans('public.pending') }}</span>
        @endif
    </td>

    <td class="text-center">{{ dateTimeFormat($comment->created_at, 'j M Y | H:i') }}</td>
</tr>
