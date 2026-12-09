import styles from "./DrivePage.module.css";

interface Props {
  pageNumber: number;
  hasMore: boolean;
  previous: () => void;
  next: () => void;
}

export default function ListPagination({ pageNumber, hasMore, previous, next }: Props) {
  if (pageNumber === 1 && !hasMore) return null;

  return (
    <nav aria-label="Pagination" className={styles.pagination}>
      <button type="button" disabled={pageNumber === 1} onClick={previous}>Previous</button>
      <span className={styles.meta}>Page {pageNumber}</span>
      <button type="button" disabled={!hasMore} onClick={next}>Next</button>
    </nav>
  );
}
