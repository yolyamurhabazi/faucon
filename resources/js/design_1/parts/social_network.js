(function () {
    'use strict';
    let activeInstance = null;

    function mountSocialNetwork(root) {
    if (!root || root.dataset.socialInitialized === 'true') return null;
    root.dataset.socialInitialized = 'true';
    const lifecycle = new AbortController();
    const listen = (target, type, handler, options = {}) => target?.addEventListener(type, handler, {...options, signal: lifecycle.signal});
    const config = window.socialNetworkConfig || {}; const csrf = document.querySelector('meta[name="csrf-token"]')?.content || '';
    const feed = root.querySelector('.js-social-feed'); const loadMore = root.querySelector('.js-social-load-more'); const sentinel = root.querySelector('.js-social-infinite-sentinel');
    const storiesTrack = root.querySelector('.js-social-stories'); const storyViewer = root.querySelector('.js-social-story-viewer'); let storyTimer = null;
    const pendingForms = new WeakSet(); let activeTab = root.dataset.activeTab || 'for_you'; let nextCursor = loadMore?.dataset.nextCursor || ''; let loadingFeed = false; let lastEventId = 0; let pollingDelay = (config.pollingSeconds || 15) * 1000; let pollingTimer = null;
    const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches; const saveData = navigator.connection?.saveData === true; const videoSessions = new Map(); let activeVideo = null;
    const reportedHealth = new Set();
    const reportHealth = type => { if(!config.healthUrl || reportedHealth.has(type)) return; reportedHealth.add(type); fetch(config.healthUrl,{method:'POST',credentials:'same-origin',headers:{'Content-Type':'application/json','Accept':'application/json','X-CSRF-TOKEN':csrf},body:JSON.stringify({events:[type]})}).catch(()=>{}); };

    const request = async (url, options = {}) => {
        try { return await window.ajaxRequest(url, options); }
        catch (error) { if(error.name!=='AbortError')reportHealth('ajax_error'); throw error; }
    };
    const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;
    const uuid = () => window.crypto?.randomUUID?.() || 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, character => {
        const random = Math.floor(Math.random() * 16); const value = character === 'x' ? random : (random & 0x3) | 0x8; return value.toString(16);
    });
    const copyText = async value => {
        if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(value);
        const input = document.createElement('textarea'); input.value = value; input.setAttribute('readonly', ''); input.style.position = 'fixed'; input.style.opacity = '0';
        document.body.appendChild(input); input.select(); const copied = document.execCommand('copy'); input.remove();
        if (!copied) throw new Error(config.translations?.error || 'Copy failed');
    };
    let visitorId; try { visitorId=localStorage.getItem('social_visitor_id'); if(!visitorId||!uuidPattern.test(visitorId))visitorId=uuid(); localStorage.setItem('social_visitor_id',visitorId); } catch(_){ visitorId=uuid(); }
    const toast = (type, message) => window.showToast ? showToast(type, '', message) : null;
    const postFor = element => element.closest('.js-social-post');
    const updateCounts = (post, result) => { const counts=result.meta?.counts || result.data?.post?.counts || result.data?.counts || {}; Object.entries(counts).forEach(([key,value]) => post?.querySelectorAll(`.js-social-${key.replace(/s$/,'')}-count`).forEach(counter=>counter.replaceChildren(String(value)))); };
    const showErrors = (form, error) => { const box=form.querySelector('.js-social-form-errors'); if(box) box.textContent=error.message; Object.entries(error.payload?.errors||{}).forEach(([name,msg])=>{ const input=form.querySelector(`[name="${CSS.escape(name)}"], [name="${CSS.escape(name)}[]"]`); input?.classList.add('is-invalid'); if(box) box.textContent += ` ${msg[0]}`; }); };
    const setCommentsPanel = (post, open = true, focusComposer = false) => {
        const panel=post?.querySelector('.js-social-comments-panel');const toggle=post?.querySelector('[data-comments-toggle]');if(!panel)return;
        panel.hidden=!open;toggle?.setAttribute('aria-expanded',open?'true':'false');
        if(open&&focusComposer)requestAnimationFrame(()=>panel.querySelector(':scope > .js-social-comment-form .js-social-comment-body')?.focus());
    };
    const resetCommentComposer = form => {
        form.reset();form.querySelector('.js-social-gif-url')?.setAttribute('value','');
        const preview=form.querySelector('.js-social-comment-gif-preview');preview?.classList.add('d-none');const image=preview?.querySelector('img');if(image)image.removeAttribute('src');
        form.querySelectorAll('.js-social-comment-popover').forEach(popover=>popover.hidden=true);
        form.querySelectorAll('.js-social-emoji-toggle,.js-social-gif-toggle').forEach(toggle=>toggle.setAttribute('aria-expanded','false'));
    };
    const closeComposerPopovers = form => {form?.querySelectorAll('.js-social-comment-popover').forEach(popover=>popover.hidden=true);form?.querySelectorAll('.js-social-emoji-toggle,.js-social-gif-toggle').forEach(toggle=>toggle.setAttribute('aria-expanded','false'));};
    const renderGifs = (picker, items) => {
        const results=picker?.querySelector('.js-social-gif-results');if(!results)return;results.replaceChildren();
        items.forEach(item=>{const button=document.createElement('button');button.type='button';button.className='js-social-gif-result social-gif-picker__result';button.dataset.gifUrl=item.url;button.setAttribute('aria-label',item.description||'GIF');const image=document.createElement('img');image.src=item.preview_url;image.alt=item.description||'';image.loading='lazy';button.appendChild(image);results.appendChild(button);});
    };
    const loadGifs = async (form, query = '') => {
        const picker=form?.querySelector('.js-social-gif-picker');const status=picker?.querySelector('.js-social-gif-status');if(!picker||!config.gifsUrl)return;
        const normalized=query.trim();if(status)status.textContent=config.translations?.searchingGifs||'';
        try {const url=new URL(config.gifsUrl,location.origin);if(normalized)url.searchParams.set('q',normalized);const result=await request(url,{requestKey:`social-gifs-${form.action}-${form.dataset.replyTarget||'root'}`});const items=result.data?.items||[];renderGifs(picker,items);if(status)status.textContent=items.length?'':(result.message||config.translations?.noGifs||'');picker.dataset.loaded='true';}
        catch(error){renderGifs(picker,[]);if(status)status.textContent=error.message||config.translations?.gifUnavailable||config.translations?.error;}
    };

    listen(document, 'submit', async event => {
        const form=event.target.closest('form[data-social-ajax]'); if(!form) return; event.preventDefault(); if(pendingForms.has(form)) return;
        if(window.ajaxConfirmAction && !(await window.ajaxConfirmAction(form)))return;
        const post=postFor(form); const shareUrl=`${location.origin}/network/posts/${post?.dataset.postId}`;
        try {
            if(form.dataset.socialShare!==undefined){if(navigator.share)await navigator.share({url:shareUrl});else{await copyText(shareUrl);toast('success',config.translations?.copied);}}
            if(form.dataset.socialCopy!==undefined){await copyText(shareUrl);toast('success',config.translations?.copied);}
        } catch(error) {if(error.name==='AbortError')return;toast('error',error.message||config.translations?.error);return;}
        pendingForms.add(form);
        const button=form.querySelector('[type="submit"]'); const optimistic=form.dataset.optimistic; const toggleButton=form.dataset.optimisticToggle!==undefined?button:null;
        const toggleSnapshot=toggleButton?{className:toggleButton.className,pressed:toggleButton.getAttribute('aria-pressed')}:null;
        if(toggleButton){const active=form.dataset.active==='1';toggleButton.classList.toggle('is-active',!active);toggleButton.classList.toggle('text-primary',!active);toggleButton.setAttribute('aria-pressed',active?'false':'true');}
        button?.classList.add('loadingbar'); form.setAttribute('aria-busy','true'); if(button) button.disabled=true;
        const reactionGroup=form.closest('.js-social-reactions'); const reactionCount=post?.querySelector('.js-social-reaction-count'); let reactionSnapshot=null;
        if(form.dataset.reactionType!==undefined&&reactionGroup){const current=reactionGroup.dataset.currentReaction||'';const next=current===form.dataset.reactionType?'':form.dataset.reactionType;const trigger=reactionGroup.querySelector('[data-toggle="dropdown"]');reactionSnapshot={current,count:reactionCount?.textContent||'0',triggerClass:trigger?.className||'',triggerPressed:trigger?.getAttribute('aria-pressed'),buttons:[...reactionGroup.querySelectorAll('[data-reaction-type] button')].map(item=>({item,className:item.className}))};const delta=!current&&next?1:(current&&!next?-1:0);if(reactionCount)reactionCount.textContent=String(Math.max(0,Number(reactionCount.textContent||0)+delta));trigger?.classList.toggle('is-active',!!next);trigger?.classList.toggle('text-primary',!!next);trigger?.setAttribute('aria-pressed',next?'true':'false');reactionGroup.dataset.currentReaction=next;}
        if(optimistic==='reaction') { const count=post?.querySelector('.js-social-reaction-count'); if(count) count.textContent=String(Math.max(0,Number(count.textContent||0)+1)); button?.classList.add('text-primary'); }
        try {
            const method=(form.querySelector('[name="_method"]')?.value || form.method || 'POST').toUpperCase(); const data=new FormData(form);
            const result=await request(form.action,{method:method==='GET'?'GET':'POST',body:method==='GET'?undefined:data,headers:{'Idempotency-Key':uuid()}});
            if(form.dataset.removePost==='true') { post?.remove(); return; }
            if(form.dataset.commentForm!==undefined && result.html?.comment) { const comments=form.dataset.replyTarget?post?.querySelector(`[data-replies-for="${CSS.escape(form.dataset.replyTarget)}"]`):post?.querySelector('.js-social-comments'); comments?.insertAdjacentHTML('beforeend',result.html.comment); resetCommentComposer(form); setCommentsPanel(post,true,false); observePost(post); window.initializeActionUi?.(comments||post); }
            if(form.classList.contains('js-social-form') && result.html?.post) { feed?.insertAdjacentHTML('afterbegin',result.html.post); if(form.dataset.resetOnSuccess==='true'){form.reset();form.querySelector('.js-social-media-preview')?.replaceChildren();} observePost(feed?.firstElementChild); window.initializeActionUi?.(feed?.firstElementChild); }
            if(form.dataset.storyForm!==undefined && result.html?.story) { const createCard=storiesTrack?.querySelector('.social-story-create');createCard?.insertAdjacentHTML('afterend',result.html.story);form.reset();form.classList.add('d-none');root.querySelector('.js-social-story-create-toggle')?.setAttribute('aria-expanded','false');window.initializeActionUi?.(storiesTrack); }
            if(form.dataset.editPost!==undefined&&result.data?.post){const body=post?.querySelector('.ui-expandable-text__content');if(body)body.textContent=String(result.data.post.body||'');form.classList.add('d-none');window.initializeActionUi?.(post);}
            if(form.dataset.reactionType!==undefined&&result.data){const group=form.closest('.js-social-reactions');group?.querySelectorAll('[data-reaction-type] button').forEach(item=>item.classList.remove('bg-primary-20'));if(result.data.active)form.querySelector('button')?.classList.add('bg-primary-20');group.dataset.currentReaction=result.data.active?result.data.type:'';const trigger=group?.querySelector('[data-toggle="dropdown"]');if(trigger){trigger.classList.toggle('is-active',!!result.data.active);trigger.classList.toggle('text-primary',!!result.data.active);trigger.classList.toggle('text-gray-500',!result.data.active);trigger.setAttribute('aria-pressed',result.data.active?'true':'false');const label=trigger.querySelector('.ui-action__label');if(label)label.textContent=result.data.active?(config.translations?.[result.data.type]||result.data.type):(config.translations?.like||'Like');}}
            if(form.dataset.toggleActive!==undefined&&result.data?.active!==undefined){const toggle=form.querySelector('button');form.dataset.active=result.data.active?'1':'0';toggle?.classList.toggle('is-active',result.data.active);toggle?.classList.toggle('text-primary',result.data.active);toggle?.classList.toggle('btn-primary',result.data.active);toggle?.classList.toggle('btn-outline-primary',!result.data.active);toggle?.setAttribute('aria-pressed',result.data.active?'true':'false');if(form.action.includes('/follow/')&&toggle){const label=toggle.querySelector('.ui-action__label');if(label)label.textContent=result.data.active?config.translations?.following:config.translations?.follow;}}
            if(form.dataset.blockUser!==undefined&&result.data?.blocked)post?.remove();
            if(form.dataset.commentReaction!==undefined&&result.data?.count!==undefined)form.querySelector('.ui-action__count')?.replaceChildren(String(result.data.count));
            if(result.data?.options){result.data.options.forEach(option=>{const optionForm=post?.querySelector(`[name="option_public_id"][value="${CSS.escape(option.public_id)}"]`)?.closest('form');optionForm?.querySelector('.js-social-poll-count')?.replaceChildren(String(option.votes??option.votes_count??0));});}
            updateCounts(post,result); if(result.message) toast('success',result.message); form.dispatchEvent(new CustomEvent('social:success',{detail:result}));
        } catch(error) { if(error.status===401){location.href=`${config.loginUrl}?redirect=${encodeURIComponent(location.pathname+location.search)}`;return;} if(toggleSnapshot&&toggleButton){toggleButton.className=toggleSnapshot.className;if(toggleSnapshot.pressed===null)toggleButton.removeAttribute('aria-pressed');else toggleButton.setAttribute('aria-pressed',toggleSnapshot.pressed);}if(reactionSnapshot&&reactionGroup){reactionGroup.dataset.currentReaction=reactionSnapshot.current;if(reactionCount)reactionCount.textContent=reactionSnapshot.count;const trigger=reactionGroup.querySelector('[data-toggle="dropdown"]');if(trigger){trigger.className=reactionSnapshot.triggerClass;if(reactionSnapshot.triggerPressed===null)trigger.removeAttribute('aria-pressed');else trigger.setAttribute('aria-pressed',reactionSnapshot.triggerPressed);}reactionSnapshot.buttons.forEach(({item,className})=>{item.className=className;});}if(optimistic==='reaction'){const count=post?.querySelector('.js-social-reaction-count');if(count)count.textContent=String(Math.max(0,Number(count.textContent||0)-1));button?.classList.remove('text-primary');} showErrors(form,error); toast('error',error.message); }
        finally { pendingForms.delete(form); button?.classList.remove('loadingbar'); form.removeAttribute('aria-busy'); if(button)button.disabled=false; }
    });

    const closeStory = () => {
        if(!storyViewer)return; clearTimeout(storyTimer);storyTimer=null;storyViewer.querySelector('video')?.pause();storyViewer.querySelector('.js-social-story-stage')?.replaceChildren();storyViewer.classList.add('d-none');storyViewer.classList.remove('is-playing');document.body.classList.remove('social-story-open');
    };
    const storyCard = story => {
        const link=document.createElement('a');link.href=story.media_url;link.className='js-social-story social-story-card';link.dataset.storyOpen=`/network/stories/${story.public_id}`;link.dataset.storyView=`/network/stories/${story.public_id}/view`;link.dataset.storyId=story.public_id;link.setAttribute('aria-label',story.author?.name||'Story');
        const media=document.createElement('span');media.className='social-story-media';const image=document.createElement('img');image.loading='lazy';image.alt='';image.src=story.media_type==='image'?story.media_url:story.author?.avatar;media.appendChild(image);
        const avatar=document.createElement('span');avatar.className='social-story-avatar';const avatarImage=document.createElement('img');avatarImage.alt='';avatarImage.src=story.author?.avatar;avatar.appendChild(avatarImage);
        const name=document.createElement('span');name.className='social-story-name';name.textContent=story.author?.name||'';link.append(media,avatar,name);return link;
    };
    const openStory = async link => {
        if(!storyViewer)return;
        try {
            const result=await request(link.dataset.storyOpen);const story=result.data?.story;if(!story)return;
            clearTimeout(storyTimer);const stage=storyViewer.querySelector('.js-social-story-stage');stage.replaceChildren();const media=document.createElement(story.media_type==='video'?'video':'img');media.src=story.media_url;media.setAttribute('aria-label',story.caption||story.author?.name||'');if(story.media_type==='video'){media.controls=true;media.autoplay=true;media.playsInline=true;media.addEventListener('ended',closeStory,{once:true});}stage.appendChild(media);
            const avatar=storyViewer.querySelector('.js-social-story-avatar');if(avatar){avatar.src=story.author?.avatar||'';avatar.alt=story.author?.name||'';}storyViewer.querySelector('.js-social-story-name').textContent=story.author?.name||'';storyViewer.querySelector('.js-social-story-expiry').textContent=config.translations?.expiresSoon||'';const caption=storyViewer.querySelector('.js-social-story-caption');caption.textContent=story.caption||'';caption.classList.toggle('d-none',!story.caption);
            storyViewer.classList.remove('d-none');storyViewer.classList.remove('is-playing');void storyViewer.offsetWidth;storyViewer.classList.add('is-playing');document.body.classList.add('social-story-open');storyViewer.querySelector('.js-social-story-close:not(.social-story-backdrop)')?.focus();
            request(link.dataset.storyView,{method:'POST',body:new URLSearchParams({visitor_id:visitorId})}).catch(()=>{});if(story.media_type!=='video')storyTimer=setTimeout(closeStory,7000);
        } catch(error) { toast('error',error.message||config.translations?.error); }
    };

    listen(document, 'click', event => {
        const story=event.target.closest('[data-story-open]');if(story){event.preventDefault();openStory(story);return;}
        if(event.target.closest('.js-social-story-close')){closeStory();return;}
        const storyCreate=event.target.closest('.js-social-story-create-toggle');if(storyCreate){const form=root.querySelector('.js-social-story-form');const open=form?.classList.contains('d-none');form?.classList.toggle('d-none',!open);storyCreate.setAttribute('aria-expanded',open?'true':'false');if(open)form?.querySelector('input[type="file"]')?.focus();return;}
        const videoPicker=event.target.closest('.js-social-open-video');if(videoPicker){const input=videoPicker.closest('form')?.querySelector('.js-social-media-input');if(input){input.accept='video/mp4,video/webm,video/quicktime';input.click();}return;}
        const focus=event.target.closest('.js-social-focus-comment');if(focus){const post=postFor(focus);const panel=post?.querySelector('.js-social-comments-panel');setCommentsPanel(post,panel?.hidden!==false,true);return;}
        const reply=event.target.closest('.js-social-reply-toggle');if(reply){const form=reply.closest('.js-social-comment')?.querySelector(':scope > .js-social-reply-form');const open=form?.classList.contains('d-none');form?.classList.toggle('d-none',!open);reply.setAttribute('aria-expanded',open?'true':'false');if(open)requestAnimationFrame(()=>form?.querySelector('.js-social-comment-body')?.focus());return;}
        const emojiToggle=event.target.closest('.js-social-emoji-toggle');if(emojiToggle){const form=emojiToggle.closest('.js-social-comment-form');const picker=form?.querySelector('.js-social-emoji-picker');const open=picker?.hidden!==false;closeComposerPopovers(form);if(picker)picker.hidden=!open;emojiToggle.setAttribute('aria-expanded',open?'true':'false');return;}
        const emojiOption=event.target.closest('.js-social-emoji-option');if(emojiOption){const form=emojiOption.closest('.js-social-comment-form');const input=form?.querySelector('.js-social-comment-body');if(input){const start=input.selectionStart??input.value.length;const end=input.selectionEnd??start;const before=input.value.slice(0,start);const after=input.value.slice(end);input.value=`${before}${before&& !/\s$/.test(before)?' ':''}${emojiOption.dataset.emoji}${after}`;input.dispatchEvent(new Event('input',{bubbles:true}));input.focus();input.selectionStart=input.selectionEnd=input.value.length;}closeComposerPopovers(form);return;}
        const gifToggle=event.target.closest('.js-social-gif-toggle');if(gifToggle){const form=gifToggle.closest('.js-social-comment-form');const picker=form?.querySelector('.js-social-gif-picker');const open=picker?.hidden!==false;closeComposerPopovers(form);if(picker)picker.hidden=!open;gifToggle.setAttribute('aria-expanded',open?'true':'false');if(open){if(picker?.dataset.loaded!=='true')loadGifs(form);requestAnimationFrame(()=>picker?.querySelector('.js-social-gif-query')?.focus());}return;}
        const gifSearch=event.target.closest('.js-social-gif-search');if(gifSearch){const form=gifSearch.closest('.js-social-comment-form');loadGifs(form,form?.querySelector('.js-social-gif-query')?.value||'');return;}
        const gifResult=event.target.closest('.js-social-gif-result');if(gifResult){const form=gifResult.closest('.js-social-comment-form');const url=form?.querySelector('.js-social-gif-url');const preview=form?.querySelector('.js-social-comment-gif-preview');const image=preview?.querySelector('img');if(url)url.value=gifResult.dataset.gifUrl||'';if(image)image.src=gifResult.dataset.gifUrl||'';preview?.classList.remove('d-none');closeComposerPopovers(form);form?.querySelector('.js-social-comment-body')?.focus();return;}
        const gifRemove=event.target.closest('.js-social-gif-remove');if(gifRemove){const form=gifRemove.closest('.js-social-comment-form');const url=form?.querySelector('.js-social-gif-url');if(url)url.value='';const preview=form?.querySelector('.js-social-comment-gif-preview');preview?.classList.add('d-none');preview?.querySelector('img')?.removeAttribute('src');return;}
        const poll=event.target.closest('.js-social-toggle-poll'); if(poll){const box=poll.closest('form').querySelector('.js-social-poll-options');box?.classList.toggle('d-none');box?.querySelectorAll('input').forEach(input=>input.disabled=box.classList.contains('d-none'));}
        const link=event.target.closest('.js-social-toggle-link');if(link){const box=link.closest('form').querySelector('.js-social-link-field');box?.classList.toggle('d-none');const input=box?.querySelector('input');if(input)input.disabled=box.classList.contains('d-none');}
        const hide=event.target.closest('.js-social-hide-post');if(hide)postFor(hide)?.remove();
        const edit=event.target.closest('.js-social-edit-toggle');if(edit)postFor(edit)?.querySelector('.js-social-edit-form')?.classList.toggle('d-none');
        const autoplay=event.target.closest('.js-social-autoplay-toggle');if(autoplay){const disabled=localStorage.getItem('social_autoplay')==='off';localStorage.setItem('social_autoplay',disabled?'on':'off');autoplay.classList.toggle('btn-primary',disabled);autoplay.classList.toggle('btn-outline-primary',!disabled);if(!disabled&&activeVideo)activeVideo.pause();}
        if(!event.target.closest('.js-social-comment-form'))root.querySelectorAll('.js-social-comment-form').forEach(closeComposerPopovers);
    });
    listen(document,'keydown',event=>{const query=event.target.closest('.js-social-gif-query');if(query&&event.key==='Enter'){event.preventDefault();loadGifs(query.closest('.js-social-comment-form'),query.value);}});
    listen(document, 'change', event => {const publisher=event.target.closest('.js-social-publisher');if(publisher){const option=publisher.selectedOptions[0];publisher.closest('form').querySelector('.js-social-publisher-type').value=option?.dataset.type||'';return;} const input=event.target.closest('.js-social-media-input'); if(!input)return; const preview=input.closest('form').querySelector('.js-social-media-preview'); preview.replaceChildren(); [...input.files].slice(0,10).forEach(file=>{const item=document.createElement('div');item.className='social-media-preview-item rounded-8 bg-gray-100 p-8 font-10';const name=document.createElement('div');name.className='text-truncate';name.textContent=file.name;const alt=document.createElement('input');alt.name='alt_text[]';alt.className='form-control form-control-sm mt-6';alt.maxLength=500;alt.placeholder='Alt text';item.append(name,alt);preview.appendChild(item);}); });

    const loadFeed = async (append=true) => { if(loadingFeed || (append&&!nextCursor))return;loadingFeed=true;loadMore?.classList.add('loadingbar');try{const url=new URL(config.feedUrl,location.origin);url.searchParams.set('tab',activeTab);const current=new URL(location.href);if(current.searchParams.get('tag'))url.searchParams.set('tag',current.searchParams.get('tag'));if(append&&nextCursor)url.searchParams.set('cursor',nextCursor);const result=await request(url,{requestKey:append?undefined:'social-feed-filter'});if(!append)feed.innerHTML='';feed.insertAdjacentHTML(append?'beforeend':'afterbegin',result.html?.posts||'');nextCursor=result.meta?.next_cursor||'';if(loadMore){loadMore.dataset.nextCursor=nextCursor;loadMore.classList.toggle('d-none',!nextCursor);}root.querySelector('.js-social-empty')?.classList.toggle('d-none',feed.children.length>0);root.querySelector('.js-social-new-posts')?.classList.add('d-none');observeAll();window.initializeActionUi?.(feed);}catch(error){if(error.name!=='AbortError')toast('error',error.message);}finally{loadingFeed=false;loadMore?.classList.remove('loadingbar');}};
    listen(loadMore, 'click',()=>loadFeed(true));
    root.querySelectorAll('[data-social-tab]').forEach(link=>listen(link, 'click',event=>{event.preventDefault();activeTab=link.dataset.socialTab;nextCursor='';root.querySelectorAll('[data-social-tab]').forEach(item=>{item.classList.remove('bg-primary','text-white');item.classList.add('text-gray-500');});link.classList.add('bg-primary','text-white');history.pushState({tab:activeTab},'',link.href);loadFeed(false);}));
    listen(root.querySelector('.js-social-new-posts'), 'click',()=>{nextCursor='';loadFeed(false);});
    listen(window, 'popstate',()=>{if(!root.isConnected)return;const url=new URL(location.href);activeTab=url.pathname.endsWith('/videos')?'videos':(url.searchParams.get('tab')||'for_you');nextCursor='';root.querySelectorAll('[data-social-tab]').forEach(item=>{const active=item.dataset.socialTab===activeTab;item.classList.toggle('bg-primary',active);item.classList.toggle('text-white',active);item.classList.toggle('text-gray-500',!active);});loadFeed(false);});
    const infiniteObserver=sentinel?new IntersectionObserver(entries=>{if(entries[0].isIntersecting)loadFeed(true);},{rootMargin:'500px'}):null;if(sentinel)infiniteObserver.observe(sentinel);

    const sendImpression = post => request(post.dataset.impressionUrl,{method:'POST',body:new URLSearchParams({visible_ms:'1000',source:activeTab==='videos'?'video':'feed',visitor_id:visitorId})}).then(r=>updateCounts(post,r)).catch(()=>{});
    const postObserver=new IntersectionObserver(entries=>entries.forEach(entry=>{if(entry.isIntersecting&&!entry.target.dataset.impressionSent){entry.target.dataset.impressionSent='1';setTimeout(()=>{if(entry.target.isConnected)sendImpression(entry.target);},1000);}}),{threshold:.5});
    const sendProgress = video => {const state=videoSessions.get(video);if(!state)return;const elapsed=Math.max(state.watched,Math.floor(video.currentTime||0));const duration=Math.floor(video.duration||state.duration||0);const percent=duration?Math.min(100,Math.floor(elapsed/duration*100)):0;const body=JSON.stringify({session_id:state.id,watched_seconds:elapsed,duration_seconds:duration,completion_percent:percent,milestones:[25,50,75,100].filter(x=>percent>=x),source:activeTab==='videos'?'video':'feed',visitor_id:visitorId});fetch(video.dataset.progressUrl,{method:'POST',credentials:'same-origin',keepalive:true,headers:{'Content-Type':'application/json','Accept':'application/json','X-CSRF-TOKEN':csrf,'X-Social-Visitor':visitorId},body}).catch(()=>{});state.watched=elapsed;};
    const setupHls = video => {if(!video.dataset.hls||video.dataset.hlsReady)return;video.dataset.hlsReady='1';if(video.canPlayType('application/vnd.apple.mpegurl'))video.src=video.dataset.hls;else if(window.Hls?.isSupported()){const hls=new Hls();hls.loadSource(video.dataset.hls);hls.attachMedia(video);video._socialHls=hls;}};
    const autoplayThreshold=Math.max(.25,Math.min(1,Number(config.autoplayVisibility||.65)));const videoObserver=new IntersectionObserver(entries=>entries.forEach(entry=>{const video=entry.target;if(entry.intersectionRatio>=autoplayThreshold&&!document.hidden){setupHls(video);if(activeVideo&&activeVideo!==video){sendProgress(activeVideo);activeVideo.pause();}activeVideo=video;if(!reducedMotion&&!saveData&&localStorage.getItem('social_autoplay')!=='off')video.play().catch(()=>{});}else{if(!video.paused)sendProgress(video);video.pause();}}),{threshold:[0,autoplayThreshold,1]});
    const observePost = post => {if(!post)return;postObserver.observe(post);window.initializeActionUi?.(post);post.querySelectorAll('.js-social-video').forEach(video=>{if(video.dataset.observed)return;video.dataset.observed='1';videoSessions.set(video,{id:uuid(),watched:0,duration:0});video.addEventListener('timeupdate',()=>{const s=videoSessions.get(video);if(s){s.watched=Math.max(s.watched,Math.floor(video.currentTime));s.duration=Math.floor(video.duration||0);}});video.addEventListener('ended',()=>sendProgress(video));videoObserver.observe(video);});};
    const observeAll=()=>root.querySelectorAll('.js-social-post').forEach(observePost);observeAll();listen(document,'keydown',event=>{if(event.key==='Escape'&&!storyViewer?.classList.contains('d-none'))closeStory();});listen(document,'visibilitychange',()=>{if(document.hidden){if(activeVideo){sendProgress(activeVideo);activeVideo.pause();}storyViewer?.querySelector('video')?.pause();}});listen(window,'pagehide',()=>{videoSessions.forEach((_,video)=>sendProgress(video));});

    const handleEvent = event => {lastEventId=Math.max(lastEventId,event.id||0);const payload=event.payload||{};const post=feed?.querySelector(`[data-post-id="${CSS.escape(payload.post_public_id||'')}"]`);if(event.type==='PostPublished'&&!post)root.querySelector('.js-social-new-posts')?.classList.remove('d-none');if(event.type==='ReactionChanged'&&post)post.querySelector('.js-social-reaction-count')?.replaceChildren(String(payload.count||0));if(event.type==='CommentCreated'&&post){post.querySelectorAll('.js-social-comment-count').forEach(counter=>counter.replaceChildren(String(payload.count||0)));if(payload.html&&!post.querySelector(`[data-comment-id="${payload.comment_id}"]`))post.querySelector('.js-social-comments')?.insertAdjacentHTML('beforeend',payload.html);}if(event.type==='PostRemoved')post?.remove();if(event.type==='StoryPublished'&&payload.story_public_id&&!storiesTrack?.querySelector(`[data-story-id="${CSS.escape(payload.story_public_id)}"]`)){request(`/network/stories/${encodeURIComponent(payload.story_public_id)}`).then(result=>{const story=result.data?.story;if(story)storiesTrack?.appendChild(storyCard(story));}).catch(()=>{});}if(event.type==='StoryRemoved'&&payload.story_public_id)storiesTrack?.querySelector(`[data-story-id="${CSS.escape(payload.story_public_id)}"]`)?.remove();};
    const pollEvents=async()=>{if(lifecycle.signal.aborted)return;if(document.hidden){pollingTimer=setTimeout(pollEvents,pollingDelay);return;}try{const result=await request(`${config.eventsUrl}?after=${lastEventId}`);(result.data||[]).forEach(handleEvent);lastEventId=result.meta?.last_event_id||lastEventId;pollingDelay=(config.pollingSeconds||15)*1000;}catch(_){pollingDelay=Math.min(pollingDelay*2,120000);}if(!lifecycle.signal.aborted)pollingTimer=setTimeout(pollEvents,pollingDelay);};
    if(window.Echo&&window.socialRealtimeEnabled){window.Echo.channel('professional-network.public').listen('.social.updated',handleEvent);const connection=window.Echo.connector?.pusher?.connection;connection?.bind('connected',()=>reportHealth('websocket_connected'));connection?.bind('error',()=>reportHealth('websocket_error'));connection?.bind('unavailable',()=>reportHealth('polling_fallback'));}else reportHealth('polling_fallback');
    // Polling also acts as a reconciliation stream: event ids and DOM guards
    // make it safe alongside WebSocket delivery and guarantee recovery after
    // a silent socket disconnect.
    pollingTimer=setTimeout(pollEvents,pollingDelay);

    return {
        root,
        destroy() {
            lifecycle.abort();
            clearTimeout(storyTimer);
            clearTimeout(pollingTimer);
            infiniteObserver?.disconnect();
            postObserver.disconnect();
            videoObserver.disconnect();
            videoSessions.forEach((_, video) => { video._socialHls?.destroy?.(); });
            activeVideo?.pause?.();
            if(window.Echo&&window.socialRealtimeEnabled)window.Echo.leave('professional-network.public');
            root.removeAttribute('data-social-initialized');
        }
    };
    }

    function initializeSocialNetwork(scope = document) {
        const root = scope?.matches?.('[data-social-network]')
            ? scope
            : scope?.querySelector?.('[data-social-network]') || document.querySelector('[data-social-network]');
        if (!root) {
            activeInstance?.destroy();
            activeInstance = null;
            return;
        }
        if (activeInstance?.root === root && root.dataset.socialInitialized === 'true') return;
        activeInstance?.destroy();
        activeInstance = mountSocialNetwork(root);
    }

    window.initializeSocialNetwork = initializeSocialNetwork;
    document.addEventListener('shell:mounted', event => initializeSocialNetwork(event.detail?.root || document));
    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', () => initializeSocialNetwork(document), {once: true});
    else initializeSocialNetwork(document);
})();
