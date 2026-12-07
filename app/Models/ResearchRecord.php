<?php

namespace App\Models;

use App\User;
use Astrotomic\Translatable\Contracts\Translatable as TranslatableContract;
use Astrotomic\Translatable\Translatable;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\SoftDeletes;
use Illuminate\Support\Str;

class ResearchRecord extends Model implements TranslatableContract
{
    use SoftDeletes, Translatable;

    public const TYPES = ['journal_article', 'preprint', 'book', 'book_chapter', 'thesis', 'conference_paper', 'report', 'dataset'];
    public const STATUSES = ['draft', 'submitted', 'changes_requested', 'published', 'rejected', 'withdrawn', 'retracted'];
    public const PUBLIC_STATUSES = ['published', 'withdrawn', 'retracted'];
    public const ACCESS_LEVELS = ['public', 'authenticated', 'embargo', 'private'];
    public const PUBLICATION_CLAIMS = ['community_deposit', 'external_publication', 'peer_reviewed', 'corrected', 'withdrawn', 'retracted'];

    protected $guarded = ['id'];
    public $translatedAttributes = ['title', 'abstract', 'description', 'methodology', 'results', 'limitations', 'context'];
    protected $casts = [
        'rights_confirmed' => 'boolean',
        'publication_date' => 'date',
        'submitted_at' => 'datetime',
        'published_at' => 'datetime',
        'embargo_until' => 'datetime',
        'metadata' => 'array',
    ];

    protected static function booted(): void
    {
        static::creating(function (self $record) {
            $record->public_id ??= (string) Str::uuid();
            $record->slug ??= Str::slug((string) ($record->title ?: 'research')) . '-' . Str::lower(Str::random(6));
        });
    }

    public function owner() { return $this->belongsTo(User::class, 'owner_id'); }
    public function subjects() { return $this->belongsToMany(ResearchSubject::class, 'research_record_subjects')->withPivot('is_primary'); }
    public function keywords() { return $this->hasMany(ResearchKeyword::class); }
    public function contributors() { return $this->hasMany(ResearchContributor::class)->orderBy('position'); }
    public function identifiers() { return $this->hasMany(ResearchIdentifier::class); }
    public function versions() { return $this->hasMany(ResearchVersion::class)->orderByDesc('version_number'); }
    public function currentVersion() { return $this->hasOne(ResearchVersion::class)->where('status', 'current')->latestOfMany('version_number'); }
    public function files() { return $this->hasManyThrough(ResearchFile::class, ResearchVersion::class); }
    public function references() { return $this->hasMany(ResearchReference::class)->orderBy('position'); }
    public function relations() { return $this->hasMany(ResearchRelation::class); }
    public function incomingRelations() { return $this->hasMany(ResearchRelation::class, 'related_record_id'); }
    public function editorialDecisions() { return $this->hasMany(ResearchEditorialDecision::class)->latest('created_at'); }
    public function metricEvents() { return $this->hasMany(ResearchMetricEvent::class); }
    public function metricAggregates() { return $this->hasMany(ResearchMetricAggregate::class); }
    public function comments() { return $this->morphMany(ProfessionalComment::class, 'commentable'); }
    public function reactions() { return $this->morphMany(ProfessionalReaction::class, 'reactable'); }
    public function bookmarks() { return $this->morphMany(ProfessionalBookmark::class, 'bookmarkable'); }
    public function reports() { return $this->morphMany(ProfessionalReport::class, 'reportable'); }
    public function skills() { return $this->belongsToMany(Skill::class, 'research_skill')->withPivot('relation_type')->withTimestamps(); }
    public function courses() { return $this->morphedByMany(Webinar::class, 'recordable', 'research_recordables')->withPivot('relation_role')->withTimestamps(); }
    public function projects() { return $this->morphedByMany(ProfessionalProject::class, 'recordable', 'research_recordables')->withPivot('relation_role')->withTimestamps(); }
    public function startups() { return $this->morphedByMany(Startup::class, 'recordable', 'research_recordables')->withPivot('relation_role')->withTimestamps(); }

    public function scopePublicCatalog(Builder $query): Builder
    {
        return $query->whereIn('status', self::PUBLIC_STATUSES)->whereNotNull('published_at');
    }

    public function getCanonicalUrlAttribute(): string
    {
        return url('/research/' . $this->public_id . '/' . $this->slug);
    }

    public function getIsEmbargoedAttribute(): bool
    {
        return $this->access_level === 'embargo' && (!$this->embargo_until || $this->embargo_until->isFuture());
    }
}
