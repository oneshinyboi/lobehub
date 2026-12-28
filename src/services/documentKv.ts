import type {
  DocumentKvDeleteResult,
  DocumentKvGetResult,
  DocumentKvListResult,
  DocumentKvSetResult,
} from '@lobechat/types';

import { lambdaClient } from '@/libs/trpc/client';

export interface DocumentKvDeleteParams {
  documentId: string;
  key: string;
  shared?: boolean;
}

export interface DocumentKvGetParams {
  documentId: string;
  key: string;
  shared?: boolean;
}

export interface DocumentKvListParams {
  documentId: string;
  prefix?: string;
  shared?: boolean;
}

export interface DocumentKvSetParams {
  documentId: string;
  key: string;
  shared?: boolean;
  value: string;
}

class DocumentKvService {
  delete = (params: DocumentKvDeleteParams): Promise<DocumentKvDeleteResult> =>
    lambdaClient.documentKv.delete.mutate(params);

  get = (params: DocumentKvGetParams): Promise<DocumentKvGetResult | null> =>
    lambdaClient.documentKv.get.query(params);

  list = (params: DocumentKvListParams): Promise<DocumentKvListResult> =>
    lambdaClient.documentKv.list.query(params);

  set = (params: DocumentKvSetParams): Promise<DocumentKvSetResult> =>
    lambdaClient.documentKv.set.mutate(params);
}

export const documentKvService = new DocumentKvService();
