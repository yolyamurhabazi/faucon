<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Models\ResearchRecord;
use App\Services\Research\ResearchSettingsService;
use Illuminate\Http\Request;
use XMLWriter;

class ResearchOaiController extends Controller
{
    public function index(Request $request, ResearchSettingsService $settings)
    {
        abort_if(empty(getFeaturesSettings('research_repository')), 404);
        $verb = (string) $request->query('verb');
        $xml = new XMLWriter(); $xml->openMemory(); $xml->startDocument('1.0', 'UTF-8');
        $xml->startElementNs(null, 'OAI-PMH', 'http://www.openarchives.org/OAI/2.0/');
        $xml->writeAttributeNs('xsi', 'schemaLocation', 'http://www.w3.org/2001/XMLSchema-instance', 'http://www.openarchives.org/OAI/2.0/ http://www.openarchives.org/OAI/2.0/OAI-PMH.xsd');
        $xml->writeElement('responseDate', now()->utc()->format('Y-m-d\TH:i:s\Z'));
        $xml->startElement('request'); $xml->writeAttribute('verb', $verb); $xml->text(url('/oai/research')); $xml->endElement();
        if (!in_array($verb, ['Identify', 'ListMetadataFormats', 'ListSets', 'ListIdentifiers', 'ListRecords', 'GetRecord'], true)) {
            $this->error($xml, 'badVerb', 'The verb is missing or invalid.');
        } elseif ($verb === 'Identify') {
            $xml->startElement('Identify');
            $xml->writeElement('repositoryName', (string) $settings->get('oai_repository_name'));
            $xml->writeElement('baseURL', url('/oai/research')); $xml->writeElement('protocolVersion', '2.0');
            $xml->writeElement('adminEmail', (string) $settings->get('oai_admin_email'));
            $earliest = ResearchRecord::query()->publicCatalog()->oldest('published_at')->value('published_at');
            $xml->writeElement('earliestDatestamp', $earliest ? date('Y-m-d\TH:i:s\Z', strtotime($earliest)) : now()->utc()->format('Y-m-d\TH:i:s\Z'));
            $xml->writeElement('deletedRecord', 'persistent'); $xml->writeElement('granularity', 'YYYY-MM-DDThh:mm:ssZ'); $xml->endElement();
        } elseif ($verb === 'ListMetadataFormats') {
            $xml->startElement('ListMetadataFormats'); $xml->startElement('metadataFormat');
            $xml->writeElement('metadataPrefix', 'oai_dc'); $xml->writeElement('schema', 'http://www.openarchives.org/OAI/2.0/oai_dc.xsd');
            $xml->writeElement('metadataNamespace', 'http://purl.org/dc/elements/1.1/'); $xml->endElement(); $xml->endElement();
        } elseif ($verb === 'ListSets') {
            $xml->startElement('ListSets'); foreach (ResearchRecord::TYPES as $type) { $xml->startElement('set'); $xml->writeElement('setSpec', $type); $xml->writeElement('setName', trans('research.type_' . $type)); $xml->endElement(); } $xml->endElement();
        } else {
            $this->records($xml, $request, $verb);
        }
        $xml->endElement(); $xml->endDocument();
        return response($xml->outputMemory())->header('Content-Type', 'text/xml; charset=UTF-8');
    }

    private function records(XMLWriter $xml, Request $request, string $verb): void
    {
        if ($request->query('metadataPrefix', 'oai_dc') !== 'oai_dc' && $verb !== 'GetRecord') { $this->error($xml, 'cannotDisseminateFormat', 'Only oai_dc is supported.'); return; }
        $query = ResearchRecord::query()->publicCatalog()->with(['translations', 'contributors', 'subjects.translations', 'identifiers']);
        if ($request->filled('from')) $query->where('updated_at', '>=', $request->query('from'));
        if ($request->filled('until')) $query->where('updated_at', '<=', $request->query('until'));
        if ($request->filled('set')) $query->where('type', $request->query('set'));
        if ($verb === 'GetRecord') {
            $id = basename((string) $request->query('identifier')); $records = $query->where('public_id', $id)->get();
        } else $records = $query->orderBy('id')->limit(100)->get();
        if ($records->isEmpty()) { $this->error($xml, $verb === 'GetRecord' ? 'idDoesNotExist' : 'noRecordsMatch', 'No matching public record.'); return; }
        $xml->startElement($verb);
        foreach ($records as $record) {
            if ($verb === 'ListIdentifiers') $this->header($xml, $record);
            else {
                $xml->startElement('record'); $this->header($xml, $record);
                if (!in_array($record->status, ['withdrawn', 'retracted'], true)) {
                    $xml->startElement('metadata'); $this->dc($xml, $record); $xml->endElement();
                }
                $xml->endElement();
            }
        }
        $xml->endElement();
    }
    private function header(XMLWriter $xml, ResearchRecord $record): void { $xml->startElement('header'); if (in_array($record->status, ['withdrawn', 'retracted'], true)) $xml->writeAttribute('status', 'deleted'); $xml->writeElement('identifier', 'oai:' . parse_url(config('app.url'), PHP_URL_HOST) . ':research/' . $record->public_id); $xml->writeElement('datestamp', $record->updated_at->utc()->format('Y-m-d\TH:i:s\Z')); $xml->writeElement('setSpec', $record->type); $xml->endElement(); }
    private function dc(XMLWriter $xml, ResearchRecord $record): void { $xml->startElementNs('oai_dc', 'dc', 'http://www.openarchives.org/OAI/2.0/oai_dc/'); $xml->writeAttributeNs('xsi', 'schemaLocation', 'http://www.w3.org/2001/XMLSchema-instance', 'http://www.openarchives.org/OAI/2.0/oai_dc/ http://www.openarchives.org/OAI/2.0/oai_dc.xsd'); foreach (['title' => $record->title, 'description' => $record->abstract, 'type' => $record->type, 'language' => $record->language, 'date' => optional($record->publication_date)->toDateString(), 'identifier' => $record->canonical_url, 'rights' => $record->license_code] as $name => $value) if ($value) $xml->writeElementNs('dc', $name, 'http://purl.org/dc/elements/1.1/', $value); foreach ($record->contributors->where('role', 'author') as $author) $xml->writeElementNs('dc', 'creator', 'http://purl.org/dc/elements/1.1/', $author->display_name); foreach ($record->subjects as $subject) $xml->writeElementNs('dc', 'subject', 'http://purl.org/dc/elements/1.1/', $subject->title); foreach ($record->identifiers as $identifier) $xml->writeElementNs('dc', 'identifier', 'http://purl.org/dc/elements/1.1/', strtoupper($identifier->scheme) . ':' . $identifier->value); $xml->endElement(); }
    private function error(XMLWriter $xml, string $code, string $message): void { $xml->startElement('error'); $xml->writeAttribute('code', $code); $xml->text($message); $xml->endElement(); }
}
