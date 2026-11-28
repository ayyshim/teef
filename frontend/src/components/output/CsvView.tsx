import React, { useMemo } from 'react';
import { parseCsv } from '../../lib/output/formats';
import { fileExtension } from '../../lib/output/registry';
import type { RendererProps } from './types';

const MAX_ROWS = 500;

export const CsvView: React.FC<RendererProps> = ({ filePath, text }) => {
  const rows = useMemo(
    () => parseCsv(text, fileExtension(filePath) === 'tsv' ? '\t' : ','),
    [text, filePath]
  );
  if (rows.length === 0) return null;

  const [header, ...body] = rows;
  const columns = rows.reduce((n, r) => Math.max(n, r.length), 0);
  const cells = (row: string[]) => Array.from({ length: columns }, (_, i) => row[i] ?? '');

  return (
    <div>
      <div className="overflow-x-auto rounded-lg border border-[#E5E2D9] dark:border-[#283040]">
        <table className="w-full border-collapse text-[11px] text-[#1E2430] dark:text-[#E2E8F0]">
          <thead>
            <tr className="bg-[#F7F6F3] dark:bg-[#1B202C] border-b border-[#E5E2D9] dark:border-[#283040]">
              {cells(header).map((h, i) => (
                <th key={i} className="px-2.5 py-1.5 text-left font-semibold whitespace-nowrap">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {body.slice(0, MAX_ROWS).map((row, ri) => (
              <tr
                key={ri}
                className="border-b last:border-b-0 border-[#ECEAE3] dark:border-[#232A38] even:bg-[#FAF9F7] dark:even:bg-[#161B24]"
              >
                {cells(row).map((cell, ci) => (
                  <td key={ci} className="px-2.5 py-1 align-top whitespace-pre-wrap">
                    {cell}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {body.length > MAX_ROWS && (
        <p className="mt-2 text-[11px] text-[#8D93A0]">
          Showing the first {MAX_ROWS} of {body.length} rows.
        </p>
      )}
    </div>
  );
};
