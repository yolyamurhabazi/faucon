@extends('design_1.panel.layouts.panel')

@section('content')
<div class="row justify-content-center">
    <div class="col-12 col-lg-8">
        <div class="bg-white rounded-16 p-20">
            <form action="/panel/professional/feed" method="post">
                @csrf
                <textarea name="body" class="form-control" rows="3" maxlength="10000" placeholder="{{ trans('professional.share_update') }}"></textarea>
                <div class="d-flex justify-content-between mt-12">
                    <select name="visibility" class="form-control w-auto">
                        <option value="public">{{ trans('professional.public') }}</option>
                        <option value="connections">{{ trans('professional.connections') }}</option>
                    </select>
                    <button class="btn btn-primary">{{ trans('public.publish') }}</button>
                </div>
            </form>
        </div>

        @foreach($posts as $post)
            <article class="bg-white rounded-16 p-20 mt-20">
                <div class="d-flex align-items-center">
                    <img src="{{ $post->author->getAvatar(48) }}" class="size-48 rounded-circle img-cover" alt="">
                    <div class="ml-12">
                        <div class="font-14 font-weight-bold">{{ $post->author->full_name }}</div>
                        <div class="font-11 text-gray-500">{{ $post->created_at->diffForHumans() }}</div>
                    </div>
                </div>
                <div class="font-14 text-dark mt-16">{!! nl2br(e($post->body)) !!}</div>
                <div class="d-flex flex-wrap align-items-center border-top-gray-200 mt-16 pt-12">
                    <form action="/panel/professional/feed/{{ $post->public_id }}/react" method="post" class="mr-16">
                        @csrf
                        <input type="hidden" name="type" value="like">
                        <button class="btn-transparent text-gray-500">{{ trans('professional.like') }} {{ $post->reactions_count }}</button>
                    </form>
                    <form action="/panel/professional/feed/{{ $post->public_id }}/bookmark" method="post" class="mr-16">
                        @csrf
                        <button class="btn-transparent text-gray-500">{{ trans('professional.save') }}</button>
                    </form>
                    <span class="text-gray-500">{{ $post->comments_count }} {{ trans('professional.comments') }}</span>
                </div>
                <form action="/panel/professional/feed/{{ $post->public_id }}/comments" method="post" class="d-flex mt-12">
                    @csrf
                    <input name="body" class="form-control" maxlength="5000" placeholder="{{ trans('professional.write_comment') }}">
                    <button class="btn btn-outline-primary ml-8">{{ trans('public.send') }}</button>
                </form>
                @foreach($post->comments->take(3) as $comment)
                    <div class="rounded-12 bg-gray-100 p-10 mt-8">
                        <span class="font-weight-bold font-12">{{ $comment->user->full_name }}</span>
                        <span class="font-12 text-gray-500 ml-6">{{ $comment->body }}</span>
                    </div>
                @endforeach
            </article>
        @endforeach

        <div class="mt-20">{{ $posts->links() }}</div>
    </div>
</div>
@endsection
